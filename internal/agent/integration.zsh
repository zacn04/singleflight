# Opt in for this interactive shell only. Leave aliases and functions alone.
if [[ -o interactive ]] && (( ! $+functions[_singleflight_run] && ! $+aliases[_singleflight_run] )); then
  function _singleflight_run {
    if [[ -t 0 && -t 1 ]] && (( $+commands[singleflight] )); then
      command singleflight run -- "$@"
    else
      command "$@"
    fi
  }
  if (( ! $+aliases[claude] && ! $+functions[claude] )); then
    function claude { _singleflight_run claude "$@" }
  fi
  if (( ! $+aliases[opencode] && ! $+functions[opencode] )); then
    function opencode { _singleflight_run opencode "$@" }
  fi
  # The v2 CLI can install a second entry point. Keep its executable
  # name intact, even if the two names resolve to separate versions.
  if (( $+commands[opencode2] && ! $+aliases[opencode2] && ! $+functions[opencode2] )); then
    function opencode2 { _singleflight_run opencode2 "$@" }
  fi
  if (( ! $+aliases[codex] && ! $+functions[codex] )); then
    function codex { _singleflight_run codex "$@" }
  fi
fi
