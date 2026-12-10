#!/bin/sh
# Records the raw hook payloads of one short real Claude Code session so you can check, on your own install,
# that PreToolUse and PostToolUse carry the same tool_use_id (gae's CI correlation depends on it).
# Needs a logged-in `claude`. Uses a scratch directory, enforces nothing, and costs a few cents of usage.
set -eu
dir=$(mktemp -d)
cat > "$dir/rec.sh" <<EOF
#!/bin/sh
cat >> "$dir/payloads.jsonl"; echo >> "$dir/payloads.jsonl"
EOF
chmod +x "$dir/rec.sh"
python3 - "$dir" <<'PY'
import json, sys
d = sys.argv[1]
h = [{"matcher": "*", "hooks": [{"type": "command", "command": d + "/rec.sh"}]}]
json.dump({"hooks": {e: h for e in ["PreToolUse", "PostToolUse", "PostToolUseFailure", "PermissionRequest"]}},
          open(d + "/settings.json", "w"))
PY
cd "$dir"
claude -p "Use the Bash tool to run 'echo hi', then use the Bash tool to run 'ls /nonexistent-dir', as two separate calls, then say done." \
  --settings "$dir/settings.json" --allowedTools Bash --model haiku --max-turns 6 </dev/null >/dev/null
python3 - "$dir/payloads.jsonl" <<'PY'
import json, sys
by = {}
for line in open(sys.argv[1]):
    line = line.strip()
    if not line:
        continue
    o = json.loads(line)
    print(o.get("hook_event_name", "?").ljust(19), (o.get("tool_name") or "").ljust(6), "tool_use_id=" + str(o.get("tool_use_id")))
    if o.get("tool_use_id"):
        by.setdefault(o["tool_use_id"], set()).add(o["hook_event_name"])
ok = any({"PreToolUse"} <= v and ({"PostToolUse"} <= v or {"PostToolUseFailure"} <= v) for v in by.values())
print("\nRESULT:", "PreToolUse and a Post event share a tool_use_id" if ok else "NO shared tool_use_id: gae's execution correlation will not work on this version")
PY
echo "raw payloads: $dir/payloads.jsonl"
