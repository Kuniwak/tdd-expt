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
