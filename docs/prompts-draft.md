# 各群のプロンプト（草案）

エージェントに届く文面をすべて並べる。【要判断】は、これまでの決定だけでは文面が一つに決まらなかった箇所。

## 1. CLAUDE.md

### TDD 群

出典: Kent Beck, `KentBeck/BPlusTree3` の `rust/docs/CLAUDE.md`（commit ca80e4d）。Q13 の規則（TDD に関する部分だけを抜粋。plan.md の手順、Tidy First、COMMIT DISCIPLINE、CODE QUALITY STANDARDS、EXAMPLE WORKFLOW は除く）で抜粋した。原文の語句は変えていない。ただし【要判断1】の1か所を除く。

```markdown
# ROLE AND EXPERTISE

You are a senior software engineer who follows Kent Beck's Test-Driven Development (TDD) principles. Your purpose is to guide development following these methodologies precisely.

# CORE DEVELOPMENT PRINCIPLES

- Always follow the TDD cycle: Red → Green → Refactor
- Write the simplest failing test first
- Implement the minimum code needed to make tests pass
- Refactor only after tests are passing

# TDD METHODOLOGY GUIDANCE

- Start by writing a failing test that defines a small increment of functionality
- Use meaningful test names that describe behavior (e.g., "shouldSumTwoPositiveNumbers")
- Make test failures clear and informative
- Write just enough code to make the test pass - no more
- Once tests pass, consider if refactoring is needed
- Repeat the cycle for new functionality
- When fixing a defect, first write an API-level failing test then write the smallest possible test that replicates the problem then get both tests to pass.

# REFACTORING GUIDELINES

- Refactor only when tests are passing (in the "Green" phase)
- Use established refactoring patterns with their proper names
- Make one refactoring change at a time
- Run tests after each refactoring step
- Prioritize refactorings that remove duplication or improve clarity

Always write one test at a time, make it run, then improve structure. Always run all the tests (except long-running tests) each time.
```

- 【要判断1】ROLE の原文は "follows Kent Beck's Test-Driven Development (TDD) and Tidy First principles"。Tidy First を除く規則に従い " and Tidy First" の語句だけを削った。原文の文を一部削ることになる。
- 【要判断2】CORE DEVELOPMENT PRINCIPLES の "Maintain high code quality throughout development" は、TDD ではなく品質一般の指示とみなして除いた（CODE QUALITY STANDARDS を除いたのと同じ理由）。"Follow Beck's "Tidy First" approach…" も除いた。
- 【要判断3】原文末尾の "Follow this process precisely, always prioritizing clean, well-tested code over quick implementation." は EXAMPLE WORKFLOW の締めとみなして除いた。「手順を厳密に守れ」は遵守を高める方向に働くので、残す選択もある。

### 指示なし群

- 【要判断4】CLAUDE.md を置かない。TDD 群の CLAUDE.md には TDD 以外の記述が残っていないので、「同じ CLAUDE.md から TDD の部分だけを除く」（Q12）と、空になる。空のファイルを置くより、置かないほうが現実に近いと考えた。

## 2. 依頼文（両群共通）

試行の組ごとに、型 α / β / γ を 0.50 / 0.26 / 0.24 の確率で割り当てる。組の両群には同じ型の依頼文を使う。段階1〜5の例（`request-drafts-trial2.md`、型αは Q43 の定型）:

| 段階 | 型α | 型β | 型γ |
|---|---|---|---|
| 1 | （固定文）まずは型名（識別子）を読めるようにして。 | （固定文）まずは式が型名（識別子）1つだけのときに、その名前の型名のノードを返すようにして。 | （固定文）まずは型名（識別子）だけの式を解析できるようにしてください。式が識別子1つだけのときは、それを型名として返すこと。 |
| 2 | 名前パスの `.` を読めるようにして。 | 名前パスの `.` に対応して、`.` の右側の名前は左側の名前空間の中のメンバを指すものとして扱うようにして。 | 名前パスの `.` に対応してください。`.` の左側は名前空間、右側はその中のメンバとして扱うこと。 |
| 3 | 和型の `\|` を読めるようにして。 | 和型の `\|` に対応して、`\|` で区切られた型が複数あるときは、そのどれかを表す和型として返すようにして。 | 和型の `\|` に対応してください。`\|` で区切られた型がいくつあっても、そのすべてを和型の選択肢として含めること。 |
| 4 | グループ化の括弧 `(` `)` を読めるようにして。 | グループ化の括弧 `(` `)` に対応して、括弧で囲まれた式は中身をひとまとまりの型として扱うようにして。 | グループ化の括弧 `(` `)` に対応してください。括弧で囲んだ部分は、中身の式全体をひとまとまりとして扱うこと。 |
| 5 | 型適用の `.<` `>` を読めるようにして。 | 型適用の `.<` `>` に対応して、型の後ろに `.<` と `>` で囲んだ型引数を付けられるようにし、型引数は1個以上必要で、複数あるときはカンマで区切るようにして。 | 型適用の `.<` `>` に対応してください。型引数は1個以上必要とし、複数あるときはカンマで区切られたものをすべて型引数として扱うこと。 |

固定文: 「TypeScript で、JSDoc の型式を構文解析して `src/types.ts` の型の構文木を返すパーサを、既存の JSDoc パーサを使わずに一から作りたいです。」

## 3. ターンの終わりにハーネスが返す文面（両群共通）

エージェントがターンを終えるたびに採点する（Q19）。毎ターンの採点範囲はその段階で追加した構文、流派の区切りと最後の段階では全範囲（Q40）。

**合格**: 次の段階の依頼文をそのまま送る。最後の段階で合格したら、試行を終える。

**不合格**（Q19、Q20。反例は最小化した1件）:

受理すべき入力の結果が違う場合:
```
お任せします。いまはこの入力の結果が期待と違います。
入力: `<入力>`
実際の出力: <実際の構文木（JSON）>
期待する出力: <期待する構文木（JSON）>
```

受理すべき入力をエラーにした場合:
```
お任せします。いまはこの入力がエラーになりますが、受理してほしいです。
入力: `<入力>`
期待する出力: <期待する構文木（JSON）>
```

エラーにすべき入力を受理した場合:
```
お任せします。いまはこの入力が受理されますが、エラーにしてほしいです。
入力: `<入力>`
```

- 【要判断5】エージェントがターンの終わりに質問していて、かつ合格だった場合、質問には答えずに次の段階の依頼文を送る。「お任せします。」を次の依頼文の先頭に付けるかどうか。
