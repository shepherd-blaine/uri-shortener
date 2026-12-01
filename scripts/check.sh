#!/usr/bin/env bash
set -euo pipefail

base_url="${1:-http://localhost:8080}"
base_url="${base_url%/}"

for tool in curl jq; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "Для проверки нужен $tool" >&2
        exit 1
    fi
done

tmp_dir=$(mktemp -d)
trap 'rm -rf "$tmp_dir"' EXIT
body="$tmp_dir/body"
headers="$tmp_dir/headers"
user_one="$tmp_dir/user-one.cookies"
user_two="$tmp_dir/user-two.cookies"
original='https://example.com/some/long/path?source=check&lang=ru'
payload=$(jq -nc --arg url "$original" '{url: $url}')

expect_status() {
    local expected="$1"
    shift
    local actual
    local target="${!#}"
    actual=$(curl --silent --show-error --connect-timeout 3 --max-time 10 \
        --output "$body" --dump-header "$headers" --write-out '%{http_code}' "$@")
    if [[ "$actual" != "$expected" ]]; then
        echo "Ожидался HTTP $expected, получен $actual" >&2
        echo "Запрос: $target" >&2
        if [[ "$target" != "$base_url/"* ]]; then
            echo "Адрес короткой ссылки отличается от адреса проверки: $base_url" >&2
            echo 'Проверьте BASE_URL в настройках сервиса и перезапустите его.' >&2
        fi
        cat "$body" >&2
        exit 1
    fi
}

expect_status 201 --cookie-jar "$user_one" \
    --header 'Content-Type: application/json' --data "$payload" "$base_url/api/shorten"
short_url=$(jq -er '.result | select(type == "string" and length > 0)' "$body")
cookie_value=$(awk '$6 == "user_id" {print $7}' "$user_one")
[[ -n "$cookie_value" ]]
echo 'OK: ссылка создана, cookie выдана'

expect_status 307 "$short_url"
location=$(awk 'tolower($1) == "location:" {sub(/\r$/, "", $2); print $2}' "$headers")
[[ "$location" == "$original" ]]
echo 'OK: редирект ведёт на исходный URL'

expect_status 200 --cookie "$user_one" "$base_url/api/user/urls"
jq -e --arg short "$short_url" --arg original "$original" \
    'length == 1 and .[0].short_url == $short and .[0].original_url == $original' "$body" >/dev/null
echo 'OK: пользователь видит свою ссылку'

expect_status 204 --cookie-jar "$user_two" "$base_url/api/user/urls"
[[ ! -s "$body" ]]
expect_status 204 --cookie "$user_two" "$base_url/api/user/urls"
[[ ! -s "$body" ]]
expect_status 201 --cookie "$user_two" \
    --header 'Content-Type: application/json' --data "$payload" "$base_url/api/shorten"
other_url=$(jq -er '.result' "$body")
[[ "$other_url" != "$short_url" ]]
expect_status 200 --cookie "$user_two" "$base_url/api/user/urls"
jq -e --arg short "$other_url" 'length == 1 and .[0].short_url == $short' "$body" >/dev/null
expect_status 200 --cookie "$user_one" "$base_url/api/user/urls"
jq -e --arg short "$short_url" 'length == 1 and .[0].short_url == $short' "$body" >/dev/null
echo 'OK: пустой список — 204, ссылки пользователей разделены'

user_id="${cookie_value%%:*}"
signature="${cookie_value#*:}"
if [[ "${signature:0:1}" == 0 ]]; then
    signature="1${signature:1}"
else
    signature="0${signature:1}"
fi
expect_status 204 --cookie "user_id=$user_id:$signature" "$base_url/api/user/urls"
[[ ! -s "$body" ]]
awk 'tolower($1) == "set-cookie:" && $2 ~ /^user_id=/ {found=1} END {exit !found}' "$headers"
echo 'OK: подменённая подпись отвергнута, выдана новая cookie'

expect_status 401 --cookie 'user_id=' "$base_url/api/user/urls"
expect_status 401 --cookie 'user_id=broken' "$base_url/api/user/urls"
expect_status 404 "$base_url/unknown-id"
expect_status 400 --header 'Content-Type: application/json' --data '{"url":"/relative"}' "$base_url/api/shorten"
expect_status 400 --header 'Content-Type: application/json' --data '{' "$base_url/api/shorten"
echo 'OK: некорректные запросы обработаны'
echo 'Все проверки пройдены'
