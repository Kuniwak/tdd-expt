# 採点のプロトコル

採点のサーバーは、起動すると被験者の作業ディレクトリの写しを読み込み（付録 A.0）、最初の 1 行で結果を返す。

- 読み込めたとき：`{"ready": true}`
- 呼び出せないとき：`{"uncallable": <エラーメッセージ>}`

その後、標準入力から要求を 1 行ずつ読み、標準出力に応答を 1 行ずつ書く（JSON Lines）。

- **要求**：`{"input": <入力>, "mode": null | "jsdoc" | "closure" | "typescript"}`
- **応答**：`{"input": <入力>, "result": "accept" | "reject" | "timeout" | "uncallable", ...}`
  - `accept` と `reject` のとき `nanos` に `parse` の 1 回の実行時間（ナノ秒）。
  - `accept` のとき `value` に返り値を `util.inspect` で文字列にしたもの（記録用。採点には使わない。DR-069）。
  - `timeout` は 1 回の呼び出しが制限時間（θ = 60 秒）を超えたこと。次の要求の前に読み込み直す。
  - `uncallable` は読み込み直しに失敗したこと。`error` に理由。

`parse` は worker thread の中で呼び、制限時間を超えたら worker を止める。
