package dynamostore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// IdentityStore is an identity.Repository on DynamoDB: one table, every entity an item keyed by a
// partition (its kind) and a sort key (its ID, or the lookup value). Pairs that must agree are written in
// one transaction. Lists read one partition.
//
// Partitions: user, login (lower-case login -> user), token, tokenhash (digest -> token), usertoken#<user>,
// role, grant#<role>, field#<role>, audit, session, usersession#<user>, totp, code#<user>.
type IdentityStore struct {
	api   API
	table string
}

var _ identity.Repository = (*IdentityStore)(nil)

// NewIdentity returns an identity store on the named table. Create the table with EnsureIdentityTable.
func NewIdentity(api API, table string) *IdentityStore {
	return &IdentityStore{api: api, table: table}
}

// EnsureIdentityTable creates the identity table if it is missing and waits until it is active.
func (s *IdentityStore) EnsureIdentityTable(ctx context.Context) error {
	_, err := s.api.CreateTable(ctx, &dynamodb.CreateTableInput{
		TableName:   str(s.table),
		BillingMode: types.BillingModePayPerRequest,
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: str("pk"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: str("sk"), AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: str("pk"), KeyType: types.KeyTypeHash},
			{AttributeName: str("sk"), KeyType: types.KeyTypeRange},
		},
	})
	var inUse *types.ResourceInUseException
	if err != nil && !errors.As(err, &inUse) {
		return fmt.Errorf("create table %s: %w", s.table, err)
	}
	return waitTable(ctx, s.api, s.table)
}

// DeleteIdentityTable removes the table. Tests use it to clean up.
func (s *IdentityStore) DeleteIdentityTable(ctx context.Context) error {
	_, err := s.api.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: str(s.table)})
	var missing *types.ResourceNotFoundException
	if err != nil && !errors.As(err, &missing) {
		return fmt.Errorf("delete table %s: %w", s.table, err)
	}
	return nil
}

// --- low-level helpers ---

func keyOf(pk, sk string) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{"pk": sval(pk), "sk": sval(sk)}
}

// getDoc reads a JSON document into out. It reports false when the item does not exist.
func (s *IdentityStore) getDoc(ctx context.Context, pk, sk string, out any) (bool, error) {
	res, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{TableName: str(s.table), Key: keyOf(pk, sk)})
	if err != nil {
		return false, fmt.Errorf("get %s/%s: %w", pk, sk, err)
	}
	if res.Item == nil {
		return false, nil
	}
	if err := json.Unmarshal([]byte(attrS(res.Item, "doc")), out); err != nil {
		return false, fmt.Errorf("decode %s/%s: %w", pk, sk, err)
	}
	return true, nil
}

// docWrite is a put of a JSON document, optionally conditional, for a transaction.
func (s *IdentityStore) docWrite(pk, sk string, v any, cond string) (types.TransactWriteItem, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return types.TransactWriteItem{}, fmt.Errorf("encode %s/%s: %w", pk, sk, err)
	}
	put := &types.Put{
		TableName: str(s.table),
		Item: map[string]types.AttributeValue{
			"pk": sval(pk), "sk": sval(sk), "doc": sval(string(body)),
		},
	}
	if cond != "" {
		put.ConditionExpression = str(cond)
	}
	return types.TransactWriteItem{Put: put}, nil
}

// plainWrite is a put of an item with the given attributes, for a transaction.
func (s *IdentityStore) plainWrite(pk, sk string, attrs map[string]types.AttributeValue) types.TransactWriteItem {
	item := map[string]types.AttributeValue{"pk": sval(pk), "sk": sval(sk)}
	for k, v := range attrs {
		item[k] = v
	}
	return types.TransactWriteItem{Put: &types.Put{TableName: str(s.table), Item: item}}
}

func (s *IdentityStore) transact(ctx context.Context, items ...types.TransactWriteItem) error {
	_, err := s.api.TransactWriteItems(ctx, &dynamodb.TransactWriteItemsInput{TransactItems: items})
	return err
}

// queryPartition returns every item of a partition whose sort key starts with prefix, in sort-key order.
func (s *IdentityStore) queryPartition(ctx context.Context, pk, prefix string, desc bool, limit int32) ([]map[string]types.AttributeValue, error) {
	in := &dynamodb.QueryInput{
		TableName:                 str(s.table),
		ExpressionAttributeValues: map[string]types.AttributeValue{":pk": sval(pk)},
		KeyConditionExpression:    str("pk = :pk"),
		ScanIndexForward:          boolPtr(!desc),
	}
	if prefix != "" {
		in.KeyConditionExpression = str("pk = :pk AND begins_with(sk, :prefix)")
		in.ExpressionAttributeValues[":prefix"] = sval(prefix)
	}
	if limit > 0 {
		in.Limit = &limit
	}
	var out []map[string]types.AttributeValue
	for {
		page, err := s.api.Query(ctx, in)
		if err != nil {
			return nil, fmt.Errorf("query %s: %w", pk, err)
		}
		out = append(out, page.Items...)
		if page.LastEvaluatedKey == nil || (limit > 0 && int32(len(out)) >= limit) {
			return out, nil
		}
		in.ExclusiveStartKey = page.LastEvaluatedKey
	}
}

// deleteKeys removes items by key; a missing item is not an error.
func (s *IdentityStore) deleteKeys(ctx context.Context, keys []map[string]types.AttributeValue) error {
	for _, k := range keys {
		if _, err := s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{TableName: str(s.table), Key: k}); err != nil {
			return fmt.Errorf("delete item: %w", err)
		}
	}
	return nil
}

// --- users ---

func (s *IdentityStore) CreateUser(ctx context.Context, u identity.User) (identity.User, error) {
	u.ID = randomID()
	u.CreatedAt = time.Now().UTC()
	user, err := s.docWrite("user", u.ID, u, "attribute_not_exists(sk)")
	if err != nil {
		return identity.User{}, err
	}
	login := s.plainWrite("login", strings.ToLower(u.Login), map[string]types.AttributeValue{"uid": sval(u.ID)})
	login.Put.ConditionExpression = str("attribute_not_exists(sk)")
	if err := s.transact(ctx, login, user); err != nil {
		if transactionFailed(err, 0) {
			return identity.User{}, identity.ErrLoginTaken
		}
		return identity.User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

func (s *IdentityStore) UpdateUser(ctx context.Context, u identity.User) error {
	var old identity.User
	ok, err := s.getDoc(ctx, "user", u.ID, &old)
	if err != nil {
		return err
	}
	if !ok {
		return identity.ErrNotFound
	}
	u.CreatedAt = old.CreatedAt
	w, err := s.docWrite("user", u.ID, u, "attribute_exists(sk)")
	if err != nil {
		return err
	}
	if err := s.transact(ctx, w); err != nil {
		if transactionFailed(err, 0) {
			return identity.ErrNotFound
		}
		return fmt.Errorf("update user: %w", err)
	}
	return nil
}

func (s *IdentityStore) GetUser(ctx context.Context, id string) (identity.User, error) {
	var u identity.User
	ok, err := s.getDoc(ctx, "user", id, &u)
	if err != nil {
		return identity.User{}, err
	}
	if !ok {
		return identity.User{}, identity.ErrNotFound
	}
	return u, nil
}

func (s *IdentityStore) GetUserByLogin(ctx context.Context, login string) (identity.User, error) {
	res, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{TableName: str(s.table), Key: keyOf("login", strings.ToLower(login))})
	if err != nil {
		return identity.User{}, fmt.Errorf("get login: %w", err)
	}
	if res.Item == nil {
		return identity.User{}, identity.ErrNotFound
	}
	return s.GetUser(ctx, attrS(res.Item, "uid"))
}

func (s *IdentityStore) ListUsers(ctx context.Context) ([]identity.User, error) {
	items, err := s.queryPartition(ctx, "user", "", false, 0)
	if err != nil {
		return nil, err
	}
	out := make([]identity.User, 0, len(items))
	for _, it := range items {
		var u identity.User
		if err := json.Unmarshal([]byte(attrS(it, "doc")), &u); err != nil {
			return nil, fmt.Errorf("decode user: %w", err)
		}
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Login < out[j].Login })
	return out, nil
}

// --- tokens ---

func (s *IdentityStore) CreateToken(ctx context.Context, t identity.Token) (identity.Token, error) {
	t.ID = randomID()
	t.CreatedAt = time.Now().UTC()
	doc, err := s.docWrite("token", t.ID, t, "")
	if err != nil {
		return identity.Token{}, err
	}
	byHash := s.plainWrite("tokenhash", t.Hash, map[string]types.AttributeValue{"tid": sval(t.ID)})
	byHash.Put.ConditionExpression = str("attribute_not_exists(sk)")
	byUser := s.plainWrite("usertoken#"+t.UserID, t.ID, nil)
	if err := s.transact(ctx, doc, byHash, byUser); err != nil {
		if transactionFailed(err, 1) {
			return identity.Token{}, fmt.Errorf("token digest already stored")
		}
		return identity.Token{}, fmt.Errorf("create token: %w", err)
	}
	return t, nil
}

func (s *IdentityStore) TokenByHash(ctx context.Context, hash string) (identity.Token, error) {
	res, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{TableName: str(s.table), Key: keyOf("tokenhash", hash)})
	if err != nil {
		return identity.Token{}, fmt.Errorf("get token digest: %w", err)
	}
	if res.Item == nil {
		return identity.Token{}, identity.ErrNotFound
	}
	var t identity.Token
	ok, err := s.getDoc(ctx, "token", attrS(res.Item, "tid"), &t)
	if err != nil {
		return identity.Token{}, err
	}
	if !ok {
		return identity.Token{}, identity.ErrNotFound
	}
	return t, nil
}

func (s *IdentityStore) RevokeToken(ctx context.Context, id string) error {
	var t identity.Token
	ok, err := s.getDoc(ctx, "token", id, &t)
	if err != nil {
		return err
	}
	if !ok {
		return identity.ErrNotFound
	}
	now := time.Now().UTC()
	t.RevokedAt = &now
	w, err := s.docWrite("token", id, t, "")
	if err != nil {
		return err
	}
	return s.transact(ctx, w)
}

func (s *IdentityStore) ListUserTokens(ctx context.Context, userID string) ([]identity.Token, error) {
	return s.tokensOf(ctx, userID)
}

// tokensOf reads the tokens a user holds, through the user's token index.
func (s *IdentityStore) tokensOf(ctx context.Context, userID string) ([]identity.Token, error) {
	idx, err := s.queryPartition(ctx, "usertoken#"+userID, "", false, 0)
	if err != nil {
		return nil, err
	}
	var out []identity.Token
	for _, it := range idx {
		var t identity.Token
		ok, err := s.getDoc(ctx, "token", attrS(it, "sk"), &t)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, t)
		}
	}
	return out, nil
}

func (s *IdentityStore) RevokeUserTokens(ctx context.Context, userID string) error {
	tokens, err := s.tokensOf(ctx, userID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, t := range tokens {
		if t.RevokedAt != nil {
			continue
		}
		t.RevokedAt = &now
		w, err := s.docWrite("token", t.ID, t, "")
		if err != nil {
			return err
		}
		if err := s.transact(ctx, w); err != nil {
			return fmt.Errorf("revoke token %s: %w", t.ID, err)
		}
	}
	return nil
}

// --- roles, grants, field rules ---

func (s *IdentityStore) CreateRole(ctx context.Context, role identity.Role) error {
	role.CreatedAt = time.Now().UTC()
	w, err := s.docWrite("role", role.Slug, role, "attribute_not_exists(sk)")
	if err != nil {
		return err
	}
	if err := s.transact(ctx, w); err != nil {
		if transactionFailed(err, 0) {
			return identity.ErrRoleExists
		}
		return fmt.Errorf("create role: %w", err)
	}
	return nil
}

func (s *IdentityStore) GetRole(ctx context.Context, slug string) (identity.Role, error) {
	var role identity.Role
	ok, err := s.getDoc(ctx, "role", slug, &role)
	if err != nil {
		return identity.Role{}, err
	}
	if !ok {
		return identity.Role{}, identity.ErrNotFound
	}
	return role, nil
}

func (s *IdentityStore) ListRoles(ctx context.Context) ([]identity.Role, error) {
	items, err := s.queryPartition(ctx, "role", "", false, 0)
	if err != nil {
		return nil, err
	}
	out := make([]identity.Role, 0, len(items))
	for _, it := range items {
		var role identity.Role
		if err := json.Unmarshal([]byte(attrS(it, "doc")), &role); err != nil {
			return nil, fmt.Errorf("decode role: %w", err)
		}
		out = append(out, role)
	}
	return out, nil
}

// DeleteRole removes a role with its grants and field rules.
func (s *IdentityStore) DeleteRole(ctx context.Context, slug string) error {
	res, err := s.api.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName:           str(s.table),
		Key:                 keyOf("role", slug),
		ConditionExpression: str("attribute_exists(sk)"),
		ReturnValues:        types.ReturnValueAllOld,
	})
	var failed *types.ConditionalCheckFailedException
	if errors.As(err, &failed) || (err == nil && res.Attributes == nil) {
		return identity.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	for _, pk := range []string{"grant#" + slug, "field#" + slug} {
		items, err := s.queryPartition(ctx, pk, "", false, 0)
		if err != nil {
			return err
		}
		var keys []map[string]types.AttributeValue
		for _, it := range items {
			keys = append(keys, keyOf(pk, attrS(it, "sk")))
		}
		if err := s.deleteKeys(ctx, keys); err != nil {
			return err
		}
	}
	return nil
}

func (s *IdentityStore) SetGrant(ctx context.Context, role, typ string, act identity.Action, scope identity.Scope) error {
	_, err := s.api.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 str(s.table),
		Key:                       keyOf("grant#"+role, typ+"#"+string(act)),
		UpdateExpression:          str("SET #v = :s"),
		ExpressionAttributeNames:  map[string]string{"#v": "scope"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":s": sval(string(scope))},
	})
	if err != nil {
		return fmt.Errorf("set grant: %w", err)
	}
	return nil
}

func (s *IdentityStore) Grants(ctx context.Context, role, typ string) (map[identity.Action]identity.Scope, error) {
	items, err := s.queryPartition(ctx, "grant#"+role, typ+"#", false, 0)
	if err != nil {
		return nil, err
	}
	out := map[identity.Action]identity.Scope{}
	for _, it := range items {
		act := strings.TrimPrefix(attrS(it, "sk"), typ+"#")
		out[identity.Action(act)] = identity.Scope(attrS(it, "scope"))
	}
	return out, nil
}

func (s *IdentityStore) SetFieldRule(ctx context.Context, role, typ, field string, rule identity.FieldRule) error {
	_, err := s.api.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 str(s.table),
		Key:                       keyOf("field#"+role, typ+"#"+field),
		UpdateExpression:          str("SET #v = :r"),
		ExpressionAttributeNames:  map[string]string{"#v": "rule"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":r": sval(string(rule))},
	})
	if err != nil {
		return fmt.Errorf("set field rule: %w", err)
	}
	return nil
}

func (s *IdentityStore) FieldRules(ctx context.Context, role, typ string) (map[string]identity.FieldRule, error) {
	items, err := s.queryPartition(ctx, "field#"+role, typ+"#", false, 0)
	if err != nil {
		return nil, err
	}
	out := map[string]identity.FieldRule{}
	for _, it := range items {
		field := strings.TrimPrefix(attrS(it, "sk"), typ+"#")
		out[field] = identity.FieldRule(attrS(it, "rule"))
	}
	return out, nil
}

// --- audit ---

func (s *IdentityStore) AppendAudit(ctx context.Context, ev identity.AuditEvent) error {
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	// Sorted by time, then by a random suffix so two events at one instant do not collide.
	sk := fmt.Sprintf("%020d#%s", ev.At.UnixNano(), randomID())
	w, err := s.docWrite("audit", sk, ev, "")
	if err != nil {
		return err
	}
	return s.transact(ctx, w)
}

// ListAudit returns the newest events first, up to limit.
func (s *IdentityStore) ListAudit(ctx context.Context, limit int) ([]identity.AuditEvent, error) {
	if limit <= 0 {
		return nil, nil
	}
	items, err := s.queryPartition(ctx, "audit", "", true, int32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]identity.AuditEvent, 0, len(items))
	for _, it := range items {
		var ev identity.AuditEvent
		if err := json.Unmarshal([]byte(attrS(it, "doc")), &ev); err != nil {
			return nil, fmt.Errorf("decode audit event: %w", err)
		}
		out = append(out, ev)
	}
	return out, nil
}

// --- sessions ---

func (s *IdentityStore) CreateSession(ctx context.Context, sess identity.Session) error {
	doc, err := s.docWrite("session", sess.Hash, sess, "")
	if err != nil {
		return err
	}
	byUser := s.plainWrite("usersession#"+sess.UserID, sess.Hash, nil)
	return s.transact(ctx, doc, byUser)
}

func (s *IdentityStore) SessionByHash(ctx context.Context, hash string, now time.Time) (identity.Session, error) {
	var sess identity.Session
	ok, err := s.getDoc(ctx, "session", hash, &sess)
	if err != nil {
		return identity.Session{}, err
	}
	if !ok || sess.ExpiresAt.Before(now) {
		return identity.Session{}, identity.ErrNotFound
	}
	return sess, nil
}

func (s *IdentityStore) DeleteSession(ctx context.Context, hash string) error {
	var sess identity.Session
	ok, err := s.getDoc(ctx, "session", hash, &sess)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	return s.deleteKeys(ctx, []map[string]types.AttributeValue{
		keyOf("session", hash),
		keyOf("usersession#"+sess.UserID, hash),
	})
}

func (s *IdentityStore) DeleteUserSessions(ctx context.Context, userID string) error {
	items, err := s.queryPartition(ctx, "usersession#"+userID, "", false, 0)
	if err != nil {
		return err
	}
	for _, it := range items {
		if err := s.deleteKeys(ctx, []map[string]types.AttributeValue{
			keyOf("session", attrS(it, "sk")),
			keyOf("usersession#"+userID, attrS(it, "sk")),
		}); err != nil {
			return err
		}
	}
	return nil
}

// --- second factor ---

// PutTOTP stores a pending second factor. A confirmed factor is refused, and the condition is checked
// on the write, so two set-ups cannot both succeed.
func (s *IdentityStore) PutTOTP(ctx context.Context, userID string, c identity.TOTPCredential) error {
	if _, err := s.GetUser(ctx, userID); err != nil {
		return err
	}
	_, err := s.api.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: str(s.table),
		Item: map[string]types.AttributeValue{
			"pk": sval("totp"), "sk": sval(userID),
			"sealed":    sval(c.Sealed),
			"confirmed": &types.AttributeValueMemberBOOL{Value: c.Confirmed},
			"last_step": &types.AttributeValueMemberN{Value: strconv.FormatInt(c.LastStep, 10)},
		},
		ConditionExpression: str("attribute_not_exists(sk) OR confirmed = :f"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":f": &types.AttributeValueMemberBOOL{Value: false},
		},
	})
	var failed *types.ConditionalCheckFailedException
	if errors.As(err, &failed) {
		return identity.ErrTOTPAlreadyOn
	}
	if err != nil {
		return fmt.Errorf("put second factor: %w", err)
	}
	return nil
}

func (s *IdentityStore) GetTOTP(ctx context.Context, userID string) (identity.TOTPCredential, error) {
	res, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{TableName: str(s.table), Key: keyOf("totp", userID)})
	if err != nil {
		return identity.TOTPCredential{}, fmt.Errorf("get second factor: %w", err)
	}
	if res.Item == nil {
		return identity.TOTPCredential{}, identity.ErrNotFound
	}
	c := identity.TOTPCredential{Sealed: attrS(res.Item, "sealed")}
	if b, ok := res.Item["confirmed"].(*types.AttributeValueMemberBOOL); ok {
		c.Confirmed = b.Value
	}
	if n, ok := res.Item["last_step"].(*types.AttributeValueMemberN); ok {
		c.LastStep, _ = strconv.ParseInt(n.Value, 10, 64)
	}
	return c, nil
}

// RecordTOTPUse accepts a step later than the last one used, and confirms the factor. The write is
// conditional on the last step, so a code cannot be accepted twice.
func (s *IdentityStore) RecordTOTPUse(ctx context.Context, userID string, step int64) (bool, error) {
	c, err := s.GetTOTP(ctx, userID)
	if err != nil {
		return false, err
	}
	if step <= c.LastStep {
		return false, nil
	}
	_, err = s.api.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           str(s.table),
		Key:                 keyOf("totp", userID),
		UpdateExpression:    str("SET last_step = :step, confirmed = :t"),
		ConditionExpression: str("last_step < :step"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":step": &types.AttributeValueMemberN{Value: strconv.FormatInt(step, 10)},
			":t":    &types.AttributeValueMemberBOOL{Value: true},
		},
	})
	var failed *types.ConditionalCheckFailedException
	if errors.As(err, &failed) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("record second factor use: %w", err)
	}
	return true, nil
}

// ReplaceRecoveryCodes replaces a user's recovery codes with unused ones.
func (s *IdentityStore) ReplaceRecoveryCodes(ctx context.Context, userID string, digests []string) error {
	if _, err := s.GetUser(ctx, userID); err != nil {
		return err
	}
	old, err := s.queryPartition(ctx, "code#"+userID, "", false, 0)
	if err != nil {
		return err
	}
	var keys []map[string]types.AttributeValue
	for _, it := range old {
		keys = append(keys, keyOf("code#"+userID, attrS(it, "sk")))
	}
	if err := s.deleteKeys(ctx, keys); err != nil {
		return err
	}
	for _, d := range digests {
		_, err := s.api.PutItem(ctx, &dynamodb.PutItemInput{
			TableName: str(s.table),
			Item: map[string]types.AttributeValue{
				"pk": sval("code#" + userID), "sk": sval(d),
				"used": &types.AttributeValueMemberBOOL{Value: false},
			},
		})
		if err != nil {
			return fmt.Errorf("store recovery code: %w", err)
		}
	}
	return nil
}

// UseRecoveryCode spends an unused recovery code. A code that is unknown or spent returns false.
func (s *IdentityStore) UseRecoveryCode(ctx context.Context, userID, digest string) (bool, error) {
	_, err := s.api.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:           str(s.table),
		Key:                 keyOf("code#"+userID, digest),
		UpdateExpression:    str("SET used = :t"),
		ConditionExpression: str("attribute_exists(sk) AND used = :f"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":t": &types.AttributeValueMemberBOOL{Value: true},
			":f": &types.AttributeValueMemberBOOL{Value: false},
		},
	})
	var failed *types.ConditionalCheckFailedException
	if errors.As(err, &failed) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("use recovery code: %w", err)
	}
	return true, nil
}

// transactionFailed says whether a transaction was cancelled because the item at index failed its
// condition.
func transactionFailed(err error, index int) bool {
	var canceled *types.TransactionCanceledException
	if !errors.As(err, &canceled) {
		return false
	}
	if index >= len(canceled.CancellationReasons) {
		return false
	}
	return aws.ToString(canceled.CancellationReasons[index].Code) == "ConditionalCheckFailed"
}

// randomID is a new identifier. A failing random source is not recoverable, so it stops the process,
// as the memory repository does.
func randomID() string {
	id, err := newID()
	if err != nil {
		panic(err)
	}
	return id
}

// --- external identity links (ADR 0047) ---

// linkKey is the sort key of a link: the issuer and subject, separated by a newline no issuer contains.
func linkKey(issuer, subject string) string { return issuer + "\n" + subject }

// UserByEmail scans the user documents. Accounts are few and this runs only at sign-in through the
// provider, so an index is not worth its write cost yet.
func (s *IdentityStore) UserByEmail(ctx context.Context, email string) (identity.User, error) {
	if email == "" {
		return identity.User{}, identity.ErrNotFound
	}
	users, err := s.ListUsers(ctx)
	if err != nil {
		return identity.User{}, err
	}
	for _, u := range users {
		if strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}
	return identity.User{}, identity.ErrNotFound
}

// LinkIdentity writes the link in one conditional put. A link that already points at this user is kept.
func (s *IdentityStore) LinkIdentity(ctx context.Context, l identity.Link) error {
	if _, err := s.GetUser(ctx, l.UserID); err != nil {
		return err
	}
	w := s.plainWrite("link", linkKey(l.Issuer, l.Subject), map[string]types.AttributeValue{"uid": sval(l.UserID)})
	w.Put.ConditionExpression = str("attribute_not_exists(sk)")
	if err := s.transact(ctx, w); err != nil {
		if !transactionFailed(err, 0) {
			return fmt.Errorf("link identity: %w", err)
		}
		owner, err := s.linkOwner(ctx, l.Issuer, l.Subject)
		if err != nil {
			return err
		}
		if owner != l.UserID {
			return identity.ErrIdentityLinked
		}
	}
	return nil
}

func (s *IdentityStore) linkOwner(ctx context.Context, issuer, subject string) (string, error) {
	res, err := s.api.GetItem(ctx, &dynamodb.GetItemInput{TableName: str(s.table), Key: keyOf("link", linkKey(issuer, subject))})
	if err != nil {
		return "", fmt.Errorf("get link: %w", err)
	}
	if res.Item == nil {
		return "", identity.ErrNotFound
	}
	return attrS(res.Item, "uid"), nil
}

// UserByIdentity returns the user behind a linked identity.
func (s *IdentityStore) UserByIdentity(ctx context.Context, issuer, subject string) (identity.User, error) {
	owner, err := s.linkOwner(ctx, issuer, subject)
	if err != nil {
		return identity.User{}, err
	}
	return s.GetUser(ctx, owner)
}
