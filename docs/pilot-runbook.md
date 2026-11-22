# 予備実験の手順

計画 3.3 の予備実験を、ハーネスで実行する手順。
仮定は `harness-assumptions.md`（とくに A20）と `assumptions-goal2.md` にある。

## 準備（1 回だけ）

1. Docker Desktop のメモリの上限を 4 GB 程度にし、Docker Desktop を再起動する。
2. イメージを作る：`harness/env/build.sh`
3. オラクルを用意する：`harness/oracle/setup.sh`
4. 単体テストと結合テストを通す：`cd harness && go test ./...`
5. 標本を前もって作る（組 1〜10、段階 1〜5、各段階 10 回分）：
   `go run ./cmd/pregen -dir ../runs/samples -first-pair 1 -last-pair 10 -last-stage 5 -scorings 10 -phase pilot`

## 実行

各群 5 試行（組 1〜5）から始める。

```sh
cd harness
caffeinate -dims scripts/pairs.sh pilot 1 5 ../runs/pilot <トークンのファイル> ../runs/samples
```

`caffeinate` は、試行の間に Mac がスリープしないようにする。

`pairs.sh` は、組ごとに依頼文の型を抽選し、T 群と C 群を同時に始める。
どちらかの試行でハーネス側の故障が起きた組は、組ごとやり直す（3 回まで。4 回目は欠測）。
記録は `runs/pilot/pair<N>/attempt<M>/{T,C}/` に残る。

試行の間は、ホストで重い処理を動かさない。

## 各組の後

`pairs.sh` が、組ごとに故障の分類と健全性チェックを行い、どちらかでハーネス側の故障があればその組をやり直す。ログには、故障の分類を群のラベルなしで出す。試行の合間に重い処理（再実行、遵守の判定）は動かさない（A20）。

## 組 5 の後と組 10 の後（試行が動いていないとき）

```sh
go run ./cmd/compliance -harness . ../runs/pilot     # 遵守（各記録の compliance.json）。ρ+ と ρ- の両方
go run ./cmd/delta ../runs/pilot                     # φ と Δ（二通り）と判定。組 6〜10 を足した後は -extended
go run ./cmd/observe ../runs/pilot                   # 文脈の長さ、自動要約、記録用の細工への言及（両群をまとめて）
```

$\Delta$ は $\rho^{+}$ と $\rho^{-}$ のそれぞれで求め、どちらか一方でも 0.2 以上なら本実験に進む（DR-097）。判定できない試行（DR-099）は分母から除き、群別の件数を記録する。

## 5 組の後の判定

各群 5 試行の TDD 実施率から $\Delta = \phi_T - \phi_C$ を、$\rho^{+}$ と $\rho^{-}$ のそれぞれで求める。

- $\Delta^{+}$ と $\Delta^{-}$ のどちらかが 0.4 を超えれば、5 試行で判定する（本実験に進む）。両方が 0.0 未満なら、5 試行で判定する（進まない）。それ以外なら、組 6〜10 を同じ手順で追加し、各群 10 試行で判定する（DR-082 を二つの $\Delta$ に当てはめた。仮定 G21）。
- それ以外なら、5 試行で判定する（計画 2.5、本実験に進む条件は $\Delta \ge 0.2$）。

予備実験では、群ごとのコストを見ない（計画 3.1）。
両群をまとめた段階内コストの中央値から上限 $B^m_k$ を求める（`cost.Fit`、`cost.FitTime`）。

## すべての試行の後の計測

試行がすべて終わってから、ホストの負荷が試行に影響しないときに実行する。

```sh
go run ./cmd/metrics -harness . ../runs/pilot/pair*/attempt*/?     # 設計の指標 F1〜F4（design.tsv）
go run ./cmd/testability -token-file <トークンのファイル> ../runs/pilot/pair*/attempt*/?   # F5（testability.jsonl）。1 回あたりの費用と時間を測る
go run ./cmd/dataset ../runs/pilot > ../runs/pilot/cost.tsv        # 解析用のデータ
```

並べ替え検定とブートストラップの計算時間は `analysis/check_inference.R` で測る（本実験の規模のデータで 1 回の推定が約 1.2 秒）。
予備実験では群ごとのコストと設計の指標を見ない（計画 3.1）。上の出力は、両群をまとめた量と、費用と時間だけを確かめる。

## 本実験の組の数（仮定 G26、G29）

上限（`cmd/caps` の caps.json）が決まったら、次の 2 つの小さいほうを |P| とする。
- 壁時計による上限：floor(D × 24 / W)。W は較正用の組の長いほうの試行の壁時計の時間（6.1 時間）。
- 7 日間の枠による上限：floor(週の数 / u)。u = 0.31 ×（上限で頭打ちにした較正用の組のトークンのコスト ÷ 較正用の組のトークンのコスト）。どちらも両群をまとめた段階ごとのコストから求める。

本実験は `scripts/pairs.sh main <最初の組> <最後の組> <記録の場所> <トークンのファイル> <標本の場所> <caps.json>` で動かし、期限に達したら止める。
