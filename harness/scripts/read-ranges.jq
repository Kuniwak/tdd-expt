# Checks the Read ranges that harness/reading assumes against a real
# transcript (docs/pilot-runbook.md, preparation step 7; assumption G86).
# Run with jq -s -r -f on one stream-json transcript.jsonl. Over the main
# agent's answered Read calls (a subagent's and failed calls left out, as
# in reading.ReadCalls), it prints two numbers, tab-separated: the calls,
# and the calls whose result showed the lines reading.Seen.Read marks,
# that is starting at max(offset, 1) and spanning at most limit lines
# (2000 without a limit, reading.DefaultLimit). It prints no content and
# no line numbers. A result without numbered lines (an empty file) is left
# out. The line numbers are read in both forms Claude Code writes them,
# "<n><tab>" and "<n>→".
[.[] | select(.parent_tool_use_id == null)] as $e
| ([$e[] | select(.type == "assistant") | .message.content[]?
    | select(.type == "tool_use" and .name == "Read")
    | {key: .id, value: {o: (.input.offset // 0), l: (.input.limit // 2000)}}] | from_entries) as $calls
| [$e[] | select(.type == "user") | .message.content[]?
    | select(type == "object" and .type == "tool_result" and (.is_error | not) and ($calls[.tool_use_id] != null))
    | {c: $calls[.tool_use_id],
       n: [(if (.content | type) == "string" then .content else ([.content[]? | .text? // ""] | join("\n")) end)
           | split("\n")[] | capture("^ *(?<n>[0-9]+)(\t|→)")? | .n | tonumber]}
    | select(.n | length > 0)
    | (.n[0] == ([.c.o, 1] | max) and (.n[-1] - .n[0] + 1) <= .c.l)]
| [length, (map(select(.)) | length)] | @tsv
