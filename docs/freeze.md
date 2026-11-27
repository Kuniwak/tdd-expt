# 固定と凍結の記録

## 予備実験 b の前の固定

- b の対象のコミット：`40fc5b7d02640905fa7871388182011076b6cd5e`
- 計画の sha256（`shasum -a 256 docs/formal-plan.md docs/pilot-b-plan.md`）：

```
91651dee480b7e8525fc8583578eef60f790a654031bcf63c3bd85d045363048  docs/formal-plan.md
dbf797f5ce42570852a93581b403c30947aa5ec5f38823c07b290b6a38f3751f  docs/pilot-b-plan.md
```

- ハーネスと解析のコードの sha256（`git ls-tree -r 40fc5b7d02640905fa7871388182011076b6cd5e harness analysis | shasum -a 256`）：`ba19e11f5e0293e1a33639b4829ce057afa4f1f7ed73c7a6b7c124c0a8b94002`
- オラクルのホストの版（`cd harness && go run ./cmd/hostversions`）：

```
host-versions: {"java":"openjdk version \"27.0.1.0.2\" 2026-10-21\nOpenJDK Runtime Environment Temurin-27.0.1.0.2+1 (build 27.0.1.0.2+1)\nOpenJDK 64-Bit Server VM Temurin-27.0.1.0.2+1 (build 27.0.1.0.2+1, mixed mode, sharing)","node":"v26.13.0","ruby":"ruby 4.0.9 (2026-10-23 revision 3e93b23afc) +PRISM [arm64-darwin27]"}
```

## 凍結の記録

- 凍結の対象のコミット：`89073df1ac3b865a1c94a4ed69234026c0f4bc65`
- `docs/formal-plan.md` の sha256：`91651dee480b7e8525fc8583578eef60f790a654031bcf63c3bd85d045363048`
- 生成器の版（`generator.Version`）：`2026-11-23.1`
- 前もって作った標本の一覧の sha256（`find runs/samples -type f | sort | xargs shasum -a 256 | shasum -a 256`）：`49484abdde597729b2fc99d75b5e182743b9b950fd921963a8a6f5d6492da9d1`
- イメージの ID：
  - `tdd-expt-agent:latest`：`sha256:3e6c82edbaf49e18325f7ef780fc2e1c34db942597152f31d62a98d0384b4830`
  - `tdd-expt-analysis:latest`：`sha256:70003c2f5d4da65fd93e18528d05f4a11b00379b364e25e967d675b44f4f1e60`
- Docker の仮想マシンのメモリ（`docker info --format '{{.MemTotal}}'`）：`8319705088`
- ホストの版：`cd harness && go run ./cmd/hostversions -check ../docs/freeze.md` は何も出さずに 0 で終わった。上の `host-versions: ` の行のまま、書き足さない（G137）。
- `pre-pilot-b` からの差分（`git diff --stat pre-pilot-b 89073df1ac3b865a1c94a4ed69234026c0f4bc65 -- harness analysis docs/formal-plan.md docs/pilot-b-plan.md`）：なし（G121）。
- `grep -rn -- '-group ' harness/scripts harness/cmd/runtrial/main.go`：何も出さない（DR-109 の決定 2）。
- `analysis/exclude.R` は凍結の対象のコミットに入っている（G45）。

## 本実験の前に決まった値

- 上限の倍率は 32 にした（DR-122）。`runs/caps.json` の `Scale` だけを変えた。
- `cmd/paircount` の出力：
  - `command`：`-calibration ../runs/calibration -caps ../runs/caps.json -pilot ../runs/pilot -resets 1 -write-stage-plan ../runs/main/stage-plan.txt`
  - `start`：`2026-11-25`
  - `deviations`：`[]`
  - `decision`：`run every stage with 11 pairs (plan 3.4)`
- `runs/main/stage-plan.txt` の 1 行目：`# cut: none (formal-plan.md 3.4)`
- 値のファイルの sha256（`shasum -a 256 ../runs/caps.json ../runs/main/mde.tsv ../runs/main/mde-10.tsv ../runs/main/stage-plan.txt ../runs/main/timing.txt`、G122）：

```
b466b94f9db270e05a17df43bbbef8f86086a16e2f0c4a6c713abcb3bbb6c529  ../runs/caps.json
b9cec2d8916175cdbff21bb3c2e0fa9d1ef5e822418b646cb698860c275e97f2  ../runs/main/mde.tsv
a36ad7c63416c45be0e9d0a8988249d0b209dedcecd538c354299a88497d79ca  ../runs/main/mde-10.tsv
c285433449670f0f318826b8d33cf045262b69a879d82ffe747e1c780c56addf  ../runs/main/stage-plan.txt
8cb7ddfd1b04cafa6c2f7182eae17a1a3222e65c133f00f4a368c03c900e1dc2  ../runs/main/timing.txt
```

- 本実験の標本の一覧の sha256（`find ../runs/samples-main -type f | sort | xargs shasum -a 256 | shasum -a 256`）：`26512b61cf9aeae92967d17c66035cad3876911cbd257503a745d43597fadbf5`

## 本実験の途中のハーネスの修正（DR-125）

- 直した後のコミット：`fadde0e0070b5dc637a14aab74c2c2f59f4ed8eb`
- ハーネスと解析のコードの sha256（`git ls-tree -r fadde0e0070b5dc637a14aab74c2c2f59f4ed8eb harness analysis | shasum -a 256`）：`d8782b5c6ecaf92d3583bce89a8b63e4d5bdbafb243e1da19bd3734f9eba430c`
- 組 1002 の attempt 1 と attempt 2 はハーネス側の故障。組 1002 は attempt 3 から、組 1003 以降は直した後のハーネスで動かす。

## Opus 5.5 の結果を開く前に決めた報告の位置づけ（DR-129）

- 2026-11-27、Opus 5.5 の結果（群ごとの値、主要な解析と副次的な解析の出力、設計の指標）を誰も開いていない時点で、設計の指標を設計の良さの代表性の探索的な調査として報告すると決めた（DR-129）。
- この決定を記録したコミットは、この節を足したコミットである（`git log -1 -- docs/dr/129-design-metrics-as-exploration-of-representativeness.md`）。origin に push した時刻が、結果を開く前であることの記録になる。
