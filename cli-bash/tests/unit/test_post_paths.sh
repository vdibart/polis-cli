#!/bin/bash
# test_post_paths.sh - A post's address chosen by its author ('polis post --path',
# 'polis republish --path'), with the Go CLI's rules.
#
# Tests covered:
#   - post --path writes the source at the path with a signed path: line
#   - an invalid or taken path is refused
#   - republish --path moves the post, records where it came from, and the
#     rebuilt index lists the old path; a plain republish keeps the path

# Test: post at a chosen path
test_post_at_a_path() {
    setup_test_env "post_at_a_path"
    trap teardown_test_env EXIT

    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    create_sample_post "b.md" "Boogie Woogier"
    local result
    result=$("$POLIS_BIN" --json post b.md --path /writing/boogie-woogier 2>&1)
    assert_json_success "$result" "post" || return 1

    local key="content/pub.polis.core/post/writing/boogie-woogier.md"
    assert_file_exists "$key" || return 1
    assert_file_contains "$key" "path: /writing/boogie-woogier" || return 1
    assert_file_contains "content/pub.polis.core/post/writing/.versions/boogie-woogier.md" "PATH=/writing/boogie-woogier" || return 1

    # Taken, invalid, a site address, a date lookalike, a single part.
    create_sample_post "c.md" "Another"
    for bad in /writing/boogie-woogier /posts/x /20261129/x /notes /writing/x.js; do
        local out
        out=$("$POLIS_BIN" --json post c.md --path "$bad" 2>&1)
        if echo "$out" | jq -e '.status == "success"' > /dev/null 2>&1; then
            log_error "path $bad was accepted"
            return 1
        fi
    done
    log "  [OK] invalid and taken paths refused"
}

# Test: republish --path moves the post
test_republish_moves_a_post() {
    setup_test_env "republish_moves"
    trap teardown_test_env EXIT

    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1
    create_sample_post "b.md" "Boogie Woogier"
    "$POLIS_BIN" --json post b.md --path /writing/boogie-woogier > /dev/null 2>&1 || return 1
    local old="content/pub.polis.core/post/writing/boogie-woogier.md"
    append_to_file "$old" "Two."
    mkdir -p writing && echo "<p>old</p>" > writing/boogie-woogier.html

    local result
    result=$("$POLIS_BIN" --json republish "$old" --path /music/boogie 2>&1)
    assert_json_success "$result" "republish" || return 1
    local new="content/pub.polis.core/post/music/boogie.md"
    assert_file_exists "$new" || return 1
    if [ -f "$old" ]; then
        log_error "the old source is still there"
        return 1
    fi
    if [ -f writing/boogie-woogier.html ]; then
        log_error "the old page is still there"
        return 1
    fi
    assert_file_contains "$new" "path: /music/boogie" || return 1
    assert_file_contains "content/pub.polis.core/post/music/.versions/boogie.md" "MOVED_FROM=$old" || return 1
    if ! jq -e --arg p "$new" --arg o "$old" 'select(.path == $p) | .previous | index($o)' content/pub.polis.core/index.jsonl > /dev/null; then
        log_error "the rebuilt index does not list the old path"
        return 1
    fi
    if [ "$(echo "$result" | jq -r '.data.previous_path')" != "$old" ]; then
        log_error "the answer does not name where it moved from"
        return 1
    fi

    # A plain republish keeps the path.
    append_to_file "$new" "Three."
    "$POLIS_BIN" --json republish "$new" > /dev/null 2>&1 || return 1
    assert_file_contains "$new" "path: /music/boogie" || return 1
    log "  [OK] moved, recorded, kept"
}

# Run tests
run_test "Post At A Chosen Path" test_post_at_a_path
run_test "Republish Moves A Post" test_republish_moves_a_post

# Test: a comment points only at the signed source
test_comment_source_address() {
    setup_test_env "comment_source_address"
    trap teardown_test_env EXIT
    source <(sed -n '/^validate_post_path() {/,/^}/p;/^comment_source_address() {/,/^}/p' "$POLIS_BIN")
    local got
    got=$(comment_source_address https://d.example/posts/20261129/a.html)
    [ "$got" = "https://d.example/content/pub.polis.core/post/20261129/a.md" ] || { log_error "page: $got"; return 1; }
    got=$(comment_source_address https://d.example/writing/boogie-woogier)
    [ "$got" = "https://d.example/content/pub.polis.core/post/writing/boogie-woogier.md" ] || { log_error "custom: $got"; return 1; }
    if comment_source_address https://d.example/about > /dev/null; then
        log_error "a page that is no post was accepted"
        return 1
    fi
    log "  [OK] converted to the source, or refused"
}
run_test "Comment Points At The Signed Source" test_comment_source_address
