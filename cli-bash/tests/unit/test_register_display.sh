#!/bin/bash
# test_register_display.sh - 'polis register' of a domain that is another polis
# site's display website.
#
# A display website is not a polis site: registering one lists the person twice.
# register warns, naming the site it displays, and goes ahead only with
# --allow-display-website (no terminal can be asked here). A discovery service
# that cannot answer the check does not block: register says so and goes on.

# start_fake_ds <dir> <displayed origin> <source>: a discovery service that has
# no site registered, witnesses one projection, and counts registrations in
# <dir>/registers. Prints its URL.
start_fake_ds() {
    local dir="$1" origin="$2" source="$3"
    cat > "$dir/fake_ds.py" <<'PY'
import http.server, json, os, sys, urllib.parse
d, origin, source, projections_up = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4] == "1"
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def send(self, code, obj):
        b = json.dumps(obj).encode()
        self.send_response(code); self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_GET(self):
        u = urllib.parse.urlparse(self.path); q = urllib.parse.parse_qs(u.query)
        if u.path == "/v1/sites/check":
            return self.send(200, {"is_registered": False, "domain": q.get("domain", [""])[0]})
        if u.path == "/v1/projections":
            if not projections_up:
                return self.send(503, {"error": "down"})
            disp = q.get("display", [""])[0]
            ps = [{"source": source, "display": disp}] if disp == origin else []
            return self.send(200, {"projections": ps})
        self.send(404, {})
    def do_POST(self):
        n = int(self.headers.get("Content-Length", 0)); self.rfile.read(n)
        if self.path == "/v1/sites":
            with open(os.path.join(d, "registers"), "a") as f: f.write("x\n")
            return self.send(201, {"success": True, "registry_url": "https://ds/x", "created_at": "now"})
        self.send(404, {})
s = http.server.HTTPServer(("127.0.0.1", 0), H)
with open(os.path.join(d, "port"), "w") as f: f.write(str(s.server_address[1]))
s.serve_forever()
PY
    python3 "$dir/fake_ds.py" "$dir" "$origin" "$source" "${4:-1}" > /dev/null 2>&1 &
    FAKE_DS_PID=$!
    local i
    for i in $(seq 1 50); do
        [ -s "$dir/port" ] && break
        sleep 0.1
    done
    echo "http://127.0.0.1:$(cat "$dir/port")"
}

registers_in() { [ -f "$1/registers" ] && wc -l < "$1/registers" | tr -d ' ' || echo 0; }

test_register_display_website_needs_the_flag() {
    if ! command -v python3 > /dev/null 2>&1; then
        mark_skip "python3 is needed for the fake discovery service"
        return 0
    fi
    setup_test_env "register_display_flag"
    local ds_dir
    ds_dir=$(mktemp -d)
    # The www twin of the domain is the display website of dana.polis.pub.
    export DISCOVERY_SERVICE_URL
    DISCOVERY_SERVICE_URL=$(start_fake_ds "$ds_dir" "https://www.danawrites.com" "dana.polis.pub")
    trap 'kill $FAKE_DS_PID 2>/dev/null; rm -rf "$ds_dir"; teardown_test_env' EXIT

    export POLIS_BASE_URL="https://danawrites.com"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1

    local out code
    out=$("$POLIS_BIN" register < /dev/null 2>&1)
    code=$?
    if [ "$code" -eq 0 ]; then
        log "  FAIL: register of a display website without the flag exited 0: $out"
        return 1
    fi
    if [[ "$out" != *"dana.polis.pub"* ]] || [[ "$out" != *"--allow-display-website"* ]]; then
        log "  FAIL: the warning does not name the site and the flag: $out"
        return 1
    fi
    if [ "$(registers_in "$ds_dir")" != "0" ]; then
        log "  FAIL: a refused register reached the discovery service"
        return 1
    fi

    out=$("$POLIS_BIN" --json register < /dev/null 2>&1)
    if [ "$(echo "$out" | jq -r '.error.code' 2>/dev/null)" != "CONFIRMATION_REQUIRED" ]; then
        log "  FAIL: register --json without the flag: want CONFIRMATION_REQUIRED, got: $out"
        return 1
    fi

    out=$("$POLIS_BIN" register --allow-display-website < /dev/null 2>&1) || { log "  FAIL: with the flag: $out"; return 1; }
    if [ "$(registers_in "$ds_dir")" != "1" ]; then
        log "  FAIL: register --allow-display-website did not register: $out"
        return 1
    fi
    return 0
}

test_register_goes_ahead_when_no_projection_names_the_domain() {
    if ! command -v python3 > /dev/null 2>&1; then
        mark_skip "python3 is needed for the fake discovery service"
        return 0
    fi
    setup_test_env "register_display_quiet"
    local ds_dir
    ds_dir=$(mktemp -d)
    export DISCOVERY_SERVICE_URL
    DISCOVERY_SERVICE_URL=$(start_fake_ds "$ds_dir" "https://other.example" "bob.polis.pub")
    trap 'kill $FAKE_DS_PID 2>/dev/null; rm -rf "$ds_dir"; teardown_test_env' EXIT

    export POLIS_BASE_URL="https://test.example.com"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1

    local out
    out=$("$POLIS_BIN" register < /dev/null 2>&1) || { log "  FAIL: register: $out"; return 1; }
    if [[ "$out" == *"display website"* ]] || [ "$(registers_in "$ds_dir")" != "1" ]; then
        log "  FAIL: warned, or did not register: $out"
        return 1
    fi
    return 0
}

test_register_goes_ahead_when_the_check_cannot_run() {
    if ! command -v python3 > /dev/null 2>&1; then
        mark_skip "python3 is needed for the fake discovery service"
        return 0
    fi
    setup_test_env "register_display_unrun"
    local ds_dir
    ds_dir=$(mktemp -d)
    export DISCOVERY_SERVICE_URL
    DISCOVERY_SERVICE_URL=$(start_fake_ds "$ds_dir" "https://www.danawrites.com" "dana.polis.pub" 0)
    trap 'kill $FAKE_DS_PID 2>/dev/null; rm -rf "$ds_dir"; teardown_test_env' EXIT

    export POLIS_BASE_URL="https://danawrites.com"
    "$POLIS_BIN" --json init > /dev/null 2>&1 || return 1

    local out
    out=$("$POLIS_BIN" register < /dev/null 2>&1) || { log "  FAIL: an unanswered check blocked register: $out"; return 1; }
    if [[ "$out" != *"Could not check"* ]] || [ "$(registers_in "$ds_dir")" != "1" ]; then
        log "  FAIL: the unrun check was not said, or nothing was registered: $out"
        return 1
    fi
    return 0
}

run_test "Register Of A Display Website Needs --allow-display-website" test_register_display_website_needs_the_flag
run_test "Register With No Projection Naming The Domain Goes Ahead" test_register_goes_ahead_when_no_projection_names_the_domain
run_test "Register Goes Ahead When The Display Check Cannot Run" test_register_goes_ahead_when_the_check_cannot_run
