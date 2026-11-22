# 予備実験の手順

計画 3.3 の予備実験を、ハーネスで実行する手順。
仮定は `harness-assumptions.md` にある（とくに A20）。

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
scripts/pairs.sh pilot 1 5 ../runs/pilot <トークンのファイル> ../runs/samples
```

`pairs.sh` は、組ごとに依頼文の型を抽選し、T 群と C 群を同時に始める。
どちらかの試行でハーネス側の故障が起きた組は、組ごとやり直す（3 回まで。4 回目は欠測）。
記録は `runs/pilot/pair<N>/attempt<M>/{T,C}/` に残る。

試行の間は、ホストで重い処理を動かさない。

## 各組の後

```sh
go run ./cmd/health ../runs/pilot/pair*/attempt*/?        # ハーネスの健全性
go run ./cmd/replay -harness . ../runs/pilot/pair*/attempt*/?   # 再実行による遵守（compliance.json）と typescript の印
```

## 5 組の後の判定

各群 5 試行の TDD 実施率から $\Delta = \phi_T - \phi_C$ を求める。

- $0.0 \le \Delta \le 0.4$ なら、組 6〜10 を同じ手順で追加し、各群 10 試行で判定する（DR-082）。
- それ以外なら、5 試行で判定する（計画 2.5、本実験に進む条件は $\Delta \ge 0.2$）。

予備実験では、群ごとのコストを見ない（計画 3.1）。
両群をまとめた段階内コストの中央値から上限 $B^m_k$ を求める（`cost.Fit`、`cost.FitTime`）。

## 予備実験の間に作るもの（A16）

- 設計の指標（計画 3.7）
- 主要な解析（打ち切りのある混合モデル、並べ替え検定、ブートストラップ、MDE の算出）
- 遵守の判定器と独立したエージェントの分類の照合（Cohen の $\kappa \ge 0.6$、計画 3.3）
