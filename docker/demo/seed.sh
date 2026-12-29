#!/bin/sh
# Fills an empty local demo with a few records. It does nothing when authors already exist.
# The token is the public one of docker/demo.yml.
set -eu
url=${DEMO_URL:-http://localhost:8088}/api/v1
auth="Authorization: Bearer demo-token-local-only-0000000000000000"

if ! curl -sf -H "$auth" "$url/authors?pattern=all" | grep -q '"items":\[\]'; then
  echo "the demo already has content"
  exit 0
fi

# create TYPE JSON stores a published record and prints its id.
create() {
  id=$(curl -sf -H "$auth" -H 'Content-Type: application/json' -d "$2" "$url/$1" | sed -n 's/^{"id":"\([^"]*\)".*/\1/p')
  [ -n "$id" ] || { echo "could not create a record of $1" >&2; exit 1; }
  curl -sf -o /dev/null -X POST -H "$auth" "$url/$1/$id/publish"
  echo "$id"
}
text() { printf '{"type":"paragraph","content":[{"type":"text","text":"%s"}]}' "$1"; }
heading() { printf '{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"%s"}]}' "$1"; }
cell() { printf '{"type":"%s","content":[%s]}' "$1" "$(text "$2")"; }
row() { printf '{"type":"tableRow","content":[%s,%s]}' "$(cell "$1" "$2")" "$(cell "$1" "$3")"; }
table="{\"type\":\"table\",\"attrs\":{\"caption\":\"Tickets\"},\"content\":[$(row tableHeader Ticket Price),$(row tableCell Standard '40 EUR'),$(row tableCell Reduced '20 EUR')]}"

news=$(create categories '{"name":"News"}')
events=$(create categories "{\"name\":\"Events\",\"parent\":\"$news\"}")
ana=$(create authors '{"name":"Ana Nowak","email":"ana@example.org"}')
create authors '{"name":"Jan Kowalski","email":"jan@example.org"}' >/dev/null

spring=$(create articles "{\"title\":\"Spring programme in Łódź\",\"summary\":\"What happens from March to May.\",
  \"author\":\"$ana\",\"categories\":[\"$events\"],\"channels\":[\"web\",\"newsletter\"],\"featured\":true,
  \"body\":{\"type\":\"doc\",\"content\":[$(heading 'Three months of events'),$(text 'Talks, workshops and an open day.'),$table]},
  \"prices\":{\"type\":\"doc\",\"content\":[$table]}}")
create articles "{\"title\":\"How we work\",\"summary\":\"A short note about the team.\",\"author\":\"$ana\",\"categories\":[\"$news\"],
  \"body\":{\"type\":\"doc\",\"content\":[$(text 'This draft text is here to be edited.')]}}" >/dev/null

visit=$(create ctas '{"title":"Come to the open day","button":"Book a place","address":"https://example.org/book"}')
create homepage "{\"title\":\"Home\",\"sections\":[
  {\"type\":\"hero\",\"heading\":\"Welcome\"},
  {\"type\":\"prose\",\"body\":{\"type\":\"doc\",\"content\":[$(text 'A page built from sections.')]}},
  {\"type\":\"featured\",\"heading\":\"Read next\",\"articles\":[\"$spring\"]},
  {\"type\":\"shared_cta\",\"item\":\"$visit\"}]}" >/dev/null
about=$(create pages "{\"title\":\"About us\",\"sections\":[{\"type\":\"shared_cta\",\"item\":\"$visit\"}]}")
create main_menu "{\"items\":[
  {\"label\":{\"en\":\"About\",\"pl\":\"O nas\"},\"record\":{\"type\":\"pages\",\"id\":\"$about\"},
   \"children\":[{\"record\":{\"type\":\"articles\",\"id\":\"$spring\"}}]},
  {\"label\":{\"en\":\"Contact\",\"pl\":\"Kontakt\"},\"url\":\"/contact\"}]}" >/dev/null
create settings '{"title":"Demo site"}' >/dev/null
echo "demo content created"
