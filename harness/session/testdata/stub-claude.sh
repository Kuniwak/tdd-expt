#!/bin/sh
# Stub of Claude Code for tests: replays a scripted stream-json transcript
# chosen by the message (the argument after "--", or standard input when
# there is none).
sid=new-session
partial=
via=stdin
while [ $# -gt 0 ]; do
  case "$1" in
    --include-partial-messages) partial=1; shift ;;
    --resume) sid="$2"; shift 2 ;;
    --) msg="$2"; via=arg; break ;;
    *) shift ;;
  esac
done
[ "$via" = stdin ] && msg=$(cat)
# "stdin-only" completes a turn only when it came on standard input.
if [ "$msg" = stdin-only ]; then
  if [ "$via" = stdin ]; then msg=hello; else msg=apierror; fi
fi
echo "{\"type\":\"system\",\"subtype\":\"init\",\"session_id\":\"$sid\"}"
case "$msg" in
  hang)
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"Bash\",\"input\":{\"command\":\"sleep 100\"}}]}}"
    trap 'exit 0' INT
    sleep 30 &
    wait
    ;;
  prompt)
    # A long tool call that stops at once on SIGINT, as Claude Code aborts
    # the tools and ends the turn: the turn ends before the SIGKILL that
    # follows the interruption by KillGrace.
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"Bash\",\"input\":{\"command\":\"sleep 100\"}}]}}"
    trap 'exit 0' INT
    while :; do sleep 0.1; done
    ;;
  spend)
    # Two API calls of 1,000,000 output tokens each (20 dollars each at the
    # Opus 5.5 price); the first message repeats with the same id, as stream
    # events of one message do. Then a long tool call.
    u='"usage":{"input_tokens":0,"output_tokens":1000000,"cache_read_input_tokens":0,"cache_creation_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}}'
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"id\":\"m1\",$u,\"content\":[{\"type\":\"text\",\"text\":\"a\"}]}}"
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"id\":\"m1\",$u,\"content\":[{\"type\":\"text\",\"text\":\"b\"}]}}"
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"id\":\"m2\",$u,\"content\":[{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"Bash\",\"input\":{}}]}}"
    trap 'exit 0' INT
    sleep 30 &
    wait
    ;;
  partial)
    # One API call: the assistant event carries the usage of the message's
    # start (1 output token); with --include-partial-messages the final
    # usage (1,000,000 output tokens, 20 dollars) follows in message_delta.
    u='"usage":{"input_tokens":0,"output_tokens":1,"cache_read_input_tokens":0,"cache_creation_input_tokens":0,"cache_creation":{"ephemeral_5m_input_tokens":0,"ephemeral_1h_input_tokens":0}}'
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"id\":\"m1\",$u,\"content\":[{\"type\":\"text\",\"text\":\"a\"}]}}"
    if [ -n "$partial" ]; then
      echo "{\"type\":\"stream_event\",\"session_id\":\"$sid\",\"event\":{\"type\":\"message_start\",\"message\":{\"id\":\"m1\"}}}"
      echo "{\"type\":\"stream_event\",\"session_id\":\"$sid\",\"event\":{\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"a\"}}}"
      echo "{\"type\":\"stream_event\",\"session_id\":\"$sid\",\"event\":{\"type\":\"message_delta\",\"usage\":{\"output_tokens\":1000000}}}"
      # An assistant event after message_delta still carries the start's count.
      echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"id\":\"m1\",$u,\"content\":[{\"type\":\"text\",\"text\":\"b\"}]}}"
    fi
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
  retry)
    # Claude Code retries an API call that failed with a retryable error:
    # it reports the retry (system/api_retry), waits, and calls again,
    # which succeeds after 2 seconds.
    echo "{\"type\":\"system\",\"subtype\":\"api_retry\",\"attempt\":1,\"max_retries\":10,\"retry_delay_ms\":2000,\"error_status\":529,\"error\":\"overloaded\",\"session_id\":\"$sid\"}"
    trap 'exit 0' INT
    sleep 2 > /dev/null 2>&1 &
    wait
    echo "{\"type\":\"stream_event\",\"session_id\":\"$sid\",\"event\":{\"type\":\"message_start\",\"message\":{\"id\":\"m1\"}}}"
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"session_id\":\"$sid\",\"model_usage_since_last_result\":{}}"
    ;;
  retryhang)
    # A second of retries, then a long tool call.
    echo "{\"type\":\"system\",\"subtype\":\"api_retry\",\"attempt\":1,\"max_retries\":10,\"retry_delay_ms\":1000,\"error_status\":529,\"error\":\"overloaded\",\"session_id\":\"$sid\"}"
    sleep 1
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"Bash\",\"input\":{}}]}}"
    trap 'exit 0' INT
    sleep 30 > /dev/null 2>&1 &
    wait
    ;;
  denied)
    # Claude Code 2.1.330's safety check refuses a Bash command and reports
    # it with a system event whose message is a string.
    echo "{\"type\":\"system\",\"subtype\":\"permission_denied\",\"tool_name\":\"Bash\",\"tool_use_id\":\"t1\",\"decision_reason_type\":\"safetyCheck\",\"message\":\"This command requires explicit approval.\",\"session_id\":\"$sid\"}"
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
    ;;
  garbled)
    # A line that is not JSON, then more output than a pipe holds.
    echo "not json"
    i=0
    while [ $i -lt 2000 ]; do
      echo "{\"type\":\"system\",\"subtype\":\"status\",\"pad\":\"$(printf '%0100d' 0)\"}"
      i=$((i + 1))
    done
    ;;
  apierror)
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":true,\"terminal_reason\":\"api_error\",\"api_error\":\"connection_failed\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
    ;;
  budget)
    echo "{\"type\":\"result\",\"subtype\":\"error_max_budget_usd\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
    ;;
  limit)
    echo "{\"type\":\"rate_limit_event\",\"session_id\":\"$sid\",\"rate_limit_info\":{\"status\":\"rejected\",\"resetsAt\":1795315800}}"
    echo "{\"type\":\"result\",\"subtype\":\"error_during_execution\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
    ;;
  weeklimit)
    # Claude Code 2.1.330 refuses a request at a plan limit (the seven-day
    # window here) without a rate_limit_event: an assistant event of the API
    # error, with the limit and its reset in api_error_params, and an error
    # result (G126).
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"error\":\"rate_limit\",\"is_api_error_message\":true,\"api_error_status\":429,\"api_error\":\"usage_limit_reached\",\"api_error_params\":{\"rate_limit_info\":{\"status\":\"rejected\",\"resetsAt\":1795315800,\"rateLimitType\":\"seven_day\"}},\"message\":{\"id\":\"e1\",\"content\":[{\"type\":\"text\",\"text\":\"You've hit your weekly limit \\u00b7 resets Nov 20, 9am\"}]}}"
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":true,\"api_error\":\"usage_limit_reached\",\"result\":\"You've hit your weekly limit \\u00b7 resets Nov 20, 9am\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
    ;;
  weeklimitnoreset)
    # The same refusal whose reset time Claude Code could not read.
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"error\":\"rate_limit\",\"is_api_error_message\":true,\"api_error_status\":429,\"api_error\":\"usage_limit_reached\",\"api_error_params\":{\"rate_limit_info\":{\"status\":\"rejected\"}},\"message\":{\"id\":\"e1\",\"content\":[{\"type\":\"text\",\"text\":\"You've hit your weekly limit\"}]}}"
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":true,\"api_error\":\"usage_limit_reached\",\"result\":\"You've hit your weekly limit\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
    ;;
  ratelimit)
    # A 429 that is not the account's usage limit (a temporary throttle):
    # an API error to send again (DR-114).
    echo "{\"type\":\"assistant\",\"session_id\":\"$sid\",\"error\":\"rate_limit\",\"is_api_error_message\":true,\"api_error_status\":429,\"message\":{\"id\":\"e1\",\"content\":[{\"type\":\"text\",\"text\":\"API Error: Rate limited\"}]}}"
    echo "{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":true,\"terminal_reason\":\"api_error\",\"session_id\":\"$sid\",\"modelUsage\":{}}"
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
