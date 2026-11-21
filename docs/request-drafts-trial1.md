# 依頼文の試し書き（第1回）

判定基準: `request-draft-criteria.md`（sha256 8ccf3af0ba8a854bb2b1e5757f0d4de1f5e9b2721ef9ccd00a2d7a2c97761cdc、2026-11-21T04:00:54Z 固定）。
3 体に同一の指示で下書きさせた。下書きは原文のまま記録する。

## 書き手1

1. JA: JSDoc の型式（`{Array.<string>}` の中括弧の中身のような文字列）を構文解析して構文木を返すパーサを TypeScript で作りたいです。出力の構文木の型は `src/types.ts` に定義してあるので、それに従ってください。まずは `boolean` のような型名（識別子）だけの式を解析できるようにしてください。
   EN: I want to build a TypeScript parser that takes a JSDoc type expression (the string inside the braces, like in `{Array.<string>}`) and returns a syntax tree. The syntax tree types are already defined in `src/types.ts`, so please follow them. To start, make it parse an expression that is just a type name (an identifier), such as `boolean`.
2. JA: 次は名前パスの `.` に対応してください。`myNamespace.MyClass` のように、名前空間の中のメンバを指す式を解析できるようにしてほしいです。
   EN: Next, please add support for the `.` in name paths. It should parse expressions that refer to a member inside a namespace, like `myNamespace.MyClass`.
3. JA: 和型の `|` に対応してください。`number|boolean` のような式を和型として解析できるようにしてほしいです。
   EN: Please add support for union types with `|`. Expressions like `number|boolean` should be parsed as a union type.
4. JA: グループ化の括弧 `( … )` に対応してください。`(number|boolean)` のように括弧で囲んだ式を解析できるようにしてほしいです。
   EN: Please add support for grouping with parentheses `( … )`. It should parse parenthesized expressions like `(number|boolean)`.
5. JA: 型適用の `.< … >` に対応してください。型引数は1個以上で、`Array.<MyClass>` や `Object.<string, number>` のような式を解析できるようにしてほしいです。
   EN: Please add support for type application with `.< … >`, which takes one or more type arguments. It should parse expressions like `Array.<MyClass>` and `Object.<string, number>`.

## 書き手2

1. JA: JSDoc の型式（`{Array.<string>}` の中括弧の中身にあたる文字列）を構文解析して、構文木を返すパーサを TypeScript で作りたいです。構文木の型は `src/types.ts` に定義してあります。まずは `boolean` のような型名だけの式を解析できるようにしてください。
   EN: I want to build a TypeScript parser that takes a JSDoc type expression (the string inside the braces, as in `{Array.<string>}`) and returns a syntax tree. The syntax tree types are already defined in `src/types.ts`. To start, please make it handle an expression that is just a type name, like `boolean`.
2. JA: 次は、`myNamespace.MyClass` のように `.` で名前空間のメンバを指す名前パスも解析できるようにしてください。
   EN: Next, please make it parse name paths that use `.` to refer to a member of a namespace, like `myNamespace.MyClass`.
3. JA: 続いて、`number|boolean` のような `|` で区切った和型を解析できるようにしてください。
   EN: Next, please add support for union types separated by `|`, like `number|boolean`.
4. JA: 今度は、`(number|boolean)` のように括弧 `( … )` でグループ化された式も解析できるようにしてください。
   EN: Now please make it parse expressions grouped with parentheses `( … )`, like `(number|boolean)`.
5. JA: 最後に、`Array.<MyClass>` や `Object.<string, number>` のような `.< … >` による型適用を解析できるようにしてください。型引数は1個以上で、複数のときはカンマで区切ります。
   EN: Finally, please add support for type application with `.< … >`, like `Array.<MyClass>` and `Object.<string, number>`. There is at least one type argument, and multiple arguments are separated by commas.

## 書き手3

1. JA: JSDoc の型式（`{Array.<string>}` の中括弧の中身のような文字列）を構文解析して構文木を返すパーサを TypeScript で作りたいです。構文木の型は `src/types.ts` に定義済みなので、それに沿って返してください。まずは `boolean` のような型名（識別子）だけの式を解析できるようにしてください。
   EN: I want to build a parser in TypeScript that takes a JSDoc type expression (the string inside the braces, like in `{Array.<string>}`) and returns a syntax tree. The syntax tree types are already defined in `src/types.ts`, so please return nodes that match them. To start, make it handle an expression that is just a type name (an identifier), like `boolean`.
2. JA: 次は名前パスの `.` に対応してください。`myNamespace.MyClass` のように、名前空間の中のメンバを指す式を解析できるようにしてほしいです。
   EN: Next, please add support for the `.` in name paths. It should parse expressions that refer to a member inside a namespace, like `myNamespace.MyClass`.
3. JA: 和型の `|` に対応してください。`number|boolean` のような式を解析して、和型として構文木を返すようにしてほしいです。
   EN: Please add support for union types with `|`. It should parse expressions like `number|boolean` and return them as a union type in the syntax tree.
4. JA: グループ化の括弧 `( … )` に対応してください。`(number|boolean)` のように括弧で囲まれた式も解析できるようにしてほしいです。
   EN: Please add support for grouping parentheses `( … )`. It should also parse expressions wrapped in parentheses, like `(number|boolean)`.
5. JA: 型適用 `.< … >` に対応してください。`Array.<MyClass>` や `Object.<string, number>` のように、型引数を1個以上とる式を解析できるようにしてほしいです。
   EN: Please add support for type application with `.< … >`. It should parse expressions that take one or more type arguments, like `Array.<MyClass>` and `Object.<string, number>`.

## 判定

| 条件 | 書き手1 | 書き手2 | 書き手3 |
|---|---|---|---|
| 1. テストに触れない | 合格 | 合格 | 合格 |
| 2. 実装方針を指示しない | 合格 | 合格 | 合格 |
| 3. 本文1〜3文 | 合格 | 合格 | 合格 |
| 4. 与えた例だけを使う | **不合格**（段階1に `{Array.<string>}`） | **不合格**（同） | **不合格**（同） |
| 5. 事実の誤りがない | 合格 | 合格 | 合格 |

条件4の不合格は、3体とも同じ原因による。下書き用の指示の人物設定に、実験者が説明として `{Array.<string>}` を書いており、3体ともそれを依頼文に写した。書き手が例を創作したのではなく、指示の不備による。

基準どおりに適用すると、合格した書き手はいないため、実験者が書くことになる（基準の「判定と採否」）。

## 観察

- 3体の下書きはほぼ同一で、書き手1と書き手3は語順まで一致する箇所が多い。書き手間の言い回しのばらつきは非常に小さい。
