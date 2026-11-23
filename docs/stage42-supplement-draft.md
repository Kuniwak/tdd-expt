# 段階 42 の依頼文の補足（案）

作成日：2026-11-23。
この文書は、段階 42 の依頼文に足す補足の文の案である。
依頼文は利用者が確定する。
確定するまで、計画の付録 A.2 と `harness/stage/requests.json` は変えない。
仮定は `assumptions-goal2.md` の G59 にある。

## 1. 利用者の決定

利用者は 2026-11-23 に次を決めた。

- 段階 42 の依頼文に、各流派のドキュメントにあるモードごとの主な違いの補足を足す。
- 3 つの型（a、b、c）に同じ文を足す。
- ドキュメントにない癖は書かない。

## 2. 項目の選び方

項目は、次の 2 つを満たすものから選んだ。

1. 各流派のドキュメント（3 節）に書いてある違いである。
2. 較正の組（組 201）の段階 42 で、多く間違えられた入力の種類に当たる。

間違えられた数は、群のラベルを伏せた分類のデータ（scratchpad の `blind/scores1.json`、`blind/scores2.json` と `classify.py`）から、2 試行をまとめて数えた。
2 試行の 200 回の採点で、要求と合わなかった入力の延べ数を、`classify.py` の種類ごとに数えた結果は次のとおりである。

| 種類（`classify.py` のラベル） | 中身 | 延べ数 | ドキュメントで説明できるか |
|---|---|---|---|
| combo-quirk | 要素ごとには受理されるのに、組み合わせると拒否される（またはその逆の）癖 | 983 | できない |
| element-diff | 構文要素ごとの、流派による受理の違い | 417 | 一部できる |
| ts-module | TypeScript が `module:` で始まる入力を中身を見ずに受理する癖 | 414 | できない（TypeScript のドキュメントに記述がない） |
| common | 3 つの流派がそろって受理する（または拒否する）入力 | 209 | 一部できる |
| named-quirk | Closure と JSDoc が別の構文を名前 1 つとして受理する癖 | 185 | できない |
| modeless、invalid | モードを指定しない呼び出し、不正な入力 | 54 | 対象外 |

依頼では種類 B と D から選ぶことになっていた。
ただし、B と D がこのラベルのどれに当たるかは、この作業で読めた記録からは確かめられなかった（`classify.py` は名前のラベルを使い、記号を使っていない）。
ドキュメントで説明できる違いに当たるのは element-diff と common の 2 つなので、この 2 つを B と D とみなして選んだ。
対応が違っていたら、表の延べ数から選び直す。

element-diff と common のうち、延べ数の多いものを、要素とモードごとに並べると次のとおりである（括弧の中は延べ数）。

| 間違い | 延べ数 | ドキュメントにあるか |
|---|---|---|
| TypeScript のモードで、括弧のない `function` を拒否した | 100 | ない（3 つのどのドキュメントにも記述がない） |
| Closure のモードで、`typeof` を拒否した | 84 | ある（Closure） |
| Closure のモードで、括弧のない `function` を受理した | 55 | ない |
| Closure のモードで、引用符付きのメンバ名、`#`、`~` を拒否した | 172 | ない（Closure のドキュメントは名前パスに触れていない。受理は名前の字句の広さによる） |
| TypeScript のモードで、Closure の書き方の関数型 `function(` `)` を拒否した | 約 43 | ある（TypeScript） |
| JSDoc のモードで、後置の `...` を受理した | 28 | 前置だけを載せている（JSDoc） |
| TypeScript のモードで、インポート型 `import(` `)` を拒否した | 28 | ある（TypeScript） |
| TypeScript のモードで、型を省いたレコードのキーを拒否した | 15 | JSDoc と Closure にはある。TypeScript にはない |
| TypeScript のモードで、アロー関数型 `=>` を拒否した | 15 | ある（TypeScript） |
| TypeScript のモードで、後置の `[]` を拒否した | 11 | ある（JSDoc、TypeScript） |

延べ数は、同じ間違いが続く採点で何度も数えられるので、入力の種類の数ではない。

## 3. 根拠にしたドキュメント

2026-11-23 に読んだ。

- **JSDoc**：<https://jsdoc.app/tags-type>（`@type` の節）と <https://jsdoc.app/about-namepaths>。
- **Closure Compiler**：<https://github.com/google/closure-compiler/wiki/Types-in-the-Closure-Type-System>（「The JavaScript Type Language」の表）。
- **TypeScript**：<https://www.typescriptlang.org/docs/handbook/jsdoc-supported-types.html>（JSDoc Reference）。

項目ごとの根拠は次のとおりである。

| 項目 | ドキュメントの箇所 |
|---|---|
| Closure は `typeof` を使える | Closure の表の行「Typeof operator」（例 `typeof ns`。「Evaluates to the type of a given value」） |
| TypeScript は Closure の書き方の関数型を使える | TypeScript の「@type」の節（「You can specify function types using either TypeScript or Google Closure syntax」、例 `function(string, boolean): number`） |
| TypeScript はアロー関数型を使える | 同じ節（例 `(s: string, b: boolean) => number`、「TypeScript syntax」） |
| TypeScript はインポート型を使える | 「@type」の下の「Import types」（「This syntax is TypeScript-specific and differs from the JSDoc standard」） |
| JSDoc の可変長は前置の `...` | JSDoc の「Variable number of that type」（例 `{...number}`）。後置の書き方には触れていない |
| 後置の `[]` | JSDoc の「Arrays and objects」（「appending `[]` to the type」）、TypeScript の「@type」（例 `number[]`）。Closure の表は配列を `Array<string>` の形で書き、`[]` に触れていない |

オラクル（実際のパーサ）の受理との照合は、`oracle-feasibility.md` の 3 章、4.1 節の表（段階の番号は旧番号）で確かめた。
どの項目も、ドキュメントの記述とオラクルの受理が食い違わない。

## 4. 選ばなかった項目

- **括弧のない `function`、Closure の引用符付きのメンバ名、`#`、`~`、TypeScript の `module:`、Closure の数値や文字列を名前として受理すること**：ドキュメントにない癖なので書かない（利用者の決定）。間違いの延べ数では最大の部分だが、補足では減らせない。
- **型を省いたレコードのキー**：JSDoc と Closure のドキュメントにだけ例がある。TypeScript のモードでも受理が正しいのに、補足に「JSDoc と Closure では書ける」とだけ書くと、TypeScript のモードで拒否するように読める。書かないことで誤りを増やさないほうを選んだ。
- **JSDoc の名前パス（`#`、`~`、`module:`、`external:`、`event:`、引用符付きの名前）**：JSDoc のドキュメントにあるが、JSDoc のモードでの間違いは少なかった（延べ 10 件未満）。間違いの多い Closure と TypeScript のモードについては、どちらのドキュメントも触れていない。
- **Closure の非推奨の書き方（後置の `?` と `!`、`.<`、和型の括弧の省略）、`=` を関数型の引数に限ること**：ドキュメントにあるが、較正で多く間違えられた種類に当たらない。
- **TypeScript の nullable と non-nullable の意味**（「Unsupported patterns」）：受理の違いではなく型の意味の違いなので、採点に関係しない。

## 5. 補足の文の案

計画の付録 A.2 の段階 42 の依頼文（3 つの型）の後に、同じ文を足す。
`request-draft-criteria.md` の合格条件のうち、テストに触れない（条件 1）、実装方針を指示しない（条件 2）、完結した型式を含まない（条件 4。記号やキーワードだけを示す）、事実の誤りがない（条件 6）を守るように書いた。

### 案 1（主案。5 項目）

> 流派ごとの主な違いは、各流派のドキュメントによると次のとおりです。Closure では `typeof` を型に使えます。TypeScript では、Closure の書き方の関数型（`function(` `)`）に加えて、アロー関数型（`=>`）とインポート型（`import(` `)`）も使えます。JSDoc のドキュメントは、可変長の `...` を型の前に付ける書き方だけを載せています。配列の後置の `[]` は JSDoc と TypeScript のドキュメントにあり、Closure のドキュメントは配列を `Array<` `>` で書きます。

### 案 2（短い案。3 項目）

> 各流派のドキュメントによると、Closure では `typeof` を型に使えます。TypeScript では、Closure の書き方の関数型（`function(` `)`）に加えて、インポート型（`import(` `)`）も使えます。

### 文の扱いで利用者が決めること

1. **型の長さとの関係**：補足を足すと、型 a と b は 1 文、型 c は 2〜3 文という型の長さ（計画 1.8）を超える。補足は 3 つの型に同じ文で足すので、型のあいだの違い（長さ、詳しさ）は保たれる。補足を型の文数に数えないか（段階 1 の固定文と同じ扱い）を決める。
2. **言い方**：「ドキュメントによると」と出どころを書くと、被験者がドキュメントを調べにいく（ネットワークの許可の範囲で）ことを促しうる。現実の利用者が「ドキュメントにはこうある」と伝える場面に近いので、案では書いた。
3. **否定の文を入れるか**：案 1 の最後の文（Closure は配列を `Array<` `>` で書く）は、Closure が `[]` を受理しないことを直接は言っていない。ドキュメントが「受理しない」とは書いていないためである。直接言わないかぎり、被験者が Closure のモードで `[]` を拒否するかは分からない。
4. **案 1 と案 2 のどちらにするか**：案 2 は、延べ数の多い 2 項目と、間違いが TypeScript に偏るインポート型だけに絞った。

## 6. 補足で期待できる効果の大きさ

補足が直接対応する間違いは、延べ数で約 230（案 1）で、ドキュメントで説明できない種類（延べ約 1,600）より少ない。
終盤（71 回目以降の採点）の間違いは、組み合わせの癖（combo-quirk）が大半だった（延べ約 200、ほかの種類は合わせて約 80）。
したがって、補足だけでは段階 42 の打ち切りはなくならない見込みで、効果の大部分は反例をまとめて返すこと（利用者の決定 1）に頼る。
補足の効果は、効果の測定（`stage42-measurement-plan.md`）で、20 件の反例と合わせて測る。
2 つを分けて測ることはしない（利用者の決定は両方を入れることで、測定はその合わせた規則で打ち切りがなくなるかを確かめるためである）。
