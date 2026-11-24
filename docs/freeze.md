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
