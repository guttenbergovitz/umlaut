package dynamostore

import (
	"fmt"
	"math"
)

// encode turns a field value into a string whose byte order is the order the service uses (nil, then
// booleans, numbers, strings, anything else), so a DynamoDB sort key orders records as the memory path
// does. Equal values encode equally, so an encoded value also serves as an equality key.
//
// The prefixes are the ranks: 0 nil, 1 boolean, 2 number, 3 string, 4 other. A number is its IEEE bits,
// with the sign bit flipped for negatives and set for the rest, in 16 hex digits.
func encode(x any) string {
	switch v := x.(type) {
	case nil:
		return "0"
	case bool:
		if v {
			return "11"
		}
		return "10"
	case float64:
		return numberKey(v)
	case int:
		return numberKey(float64(v))
	case int64:
		return numberKey(float64(v))
	case string:
		return "3" + v
	default:
		return "4" + fmt.Sprint(v)
	}
}

func numberKey(f float64) string {
	bits := math.Float64bits(f)
	if f < 0 {
		bits = ^bits
	} else {
		bits |= 1 << 63
	}
	return fmt.Sprintf("2%016x", bits)
}
