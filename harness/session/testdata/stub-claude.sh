#!/bin/sh
# Stub of Claude Code for tests: replays a scripted stream-json transcript
# chosen by the message (the argument after "--").
sid=new-session
while [ $# -gt 0 ]; do
  case "$1" in
    --resume) sid="$2"; shift 2 ;;
    --) msg="$2"; break ;;
    *) shift ;;
  esac
done
echo "{\"type\":\"system\",\"subtype\":\"init\",\"session_id\":\"$sid\"}"
case "$msg" in
  hang)
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"Bash\",\"input\":{\"command\":\"sleep 100\"}}]}}"
    trap 'exit 0' INT
    sleep 30 &
    wait
    ;;
  subagent)
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"a1\",\"name\":\"Agent\",\"input\":{}}]}}"
    sleep 2
    echo "{\"type\":\"user\",\"session_id\":\"$sid\",\"message\":{\"content\":[{\"type\":\"tool_result\",\"tool_use_id\":\"a1\"}]}}"
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"session_id\":\"$sid\",\"model_usage_since_last_result\":{}}"
    ;;
  apierror)
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":true,\"terminal_reason\":\"api_error\",\"api_error\":\"connection_failed\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
    ;;
  limit)
    echo "{\"type\":\"rate_limit_event\",\"session_id\":\"$sid\",\"rate_limit_info\":{\"status\":\"rejected\",\"resetsAt\":1795315800}}"
    echo "{\"type\":\"result\",\"subtype\":\"error_during_execution\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
    ;;
  *)
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"Write\",\"input\":{\"file_path\":\"src/index.ts\"}}]}}"
    echo "{\"type\":\"user\",\"session_id\":\"$sid\",\"message\":{\"content\":[{\"type\":\"tool_result\",\"tool_use_id\":\"t1\"}]}}"
    echo "{\"type\":\"rate_limit_event\",\"session_id\":\"$sid\",\"rate_limit_info\":{\"status\":\"allowed\",\"resetsAt\":1}}"
    # modelUsage and total_cost_usd are cumulative over the resumed session;
    # model_usage_since_last_result holds this turn's usage.
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"session_id\":\"$sid\",\"total_cost_usd\":0.5,\"modelUsage\":{\"claude-opus-5-5\":{\"inputTokens\":40,\"outputTokens\":900,\"cacheReadInputTokens\":376020,\"cacheCreationInputTokens\":142410,\"cacheCreationEphemeral5mInputTokens\":0,\"cacheCreationEphemeral1hInputTokens\":142410,\"costUSD\":0.5}},\"model_usage_since_last_result\":{\"claude-opus-5-5\":{\"inputTokens\":4,\"outputTokens\":90,\"cacheReadInputTokens\":37602,\"cacheCreationInputTokens\":14241,\"cacheCreationEphemeral5mInputTokens\":0,\"cacheCreationEphemeral1hInputTokens\":14241,\"costUSD\":0.1232644}}}"
    ;;
esac
