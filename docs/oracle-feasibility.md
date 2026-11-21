# オラクルの実現可能性の確認（JSDoc 型式の実在パーサ 4 種）

## 0. この文書について

- 目的：`formal-plan.md` の 1.2〜1.5 節が前提にしている 4 つのオラクル（JSDoc、Closure Compiler、JSDuck、TypeScript の型式パーサ）が、実際に動き、構文木を返し、段階の例を受理するかを確かめる。
- 調査日：2026-11-21。
- 表記：【確認】は実際に動かして確かめた事実、またはソースを読んで確かめた事実。【推測】は確かめていない推論。
- 入力は `stages-v2.md` 4 章の「例となる入力」の列と、それを補う追加入力である。
  段階 17〜19 と 21〜22 には、その段階の要素だけを使う最小の変種（例：`event:Member`、`number,boolean`）も加えた。

## 1. 要約

- 4 つとも動いた【確認】。
  ただし構文木を返すのは catharsis（JSDoc）、Closure、TypeScript の 3 つで、JSDuck の型パーサは真偽値と HTML 文字列しか返さない【確認】。
  JSDuck の木は、Ruby の TracePoint で再帰下降の呼び出しを記録すれば、ソースを変えずに得られた【確認】。
- 除外候補 6 段階のうち、外すべきなのは段階 21（`(number,boolean)`）と段階 22（`(number||boolean)`）の 2 つである。
  この 2 つは 4 つのオラクルのすべてが拒否した【確認】。
  段階 17、18、19 は catharsis が、段階 37 は catharsis、JSDuck、TypeScript が受理した【確認】。
  したがって $n = 41$ になる。
- 段階 21、22 以外の段階の例は、その段階で有効なオラクルの少なくとも 1 つが受理した【確認】。
- 計画書の「許容集合 $A_k(x)$ を、有効なオラクルの木の射影の和集合とする」定義には、そのままでは問題がある。
  catharsis と Closure は、名前の字句が広く、段階 31〜34 の例（`"blah"`、`42`、`Ext.Element/Object`、`String...`）を **1 つの型名** として受理する【確認】。
  和集合をとると「型名」という未導入構文ではない解釈が許容集合に入り、その段階の新しい構文を実装しなくても合格できてしまう【推測：生成器と被験者の実装しだい】。
  6 章で修正案を示す。
- 段階 1 の「識別子 1 つだけの式は型名」と矛盾する木を返す例が、catharsis と TypeScript にあった【確認】。
  catharsis は `Function` と `function` を引数 0 個の関数型、`null`、`undefined` をリテラルとして返し、TypeScript は `boolean` などをキーワードのノード、`module` を名前パスのノードとして返す。
  多くは射影で名前に戻せるが、catharsis の `Function` は `function()` と区別できない（4 章）。

## 2. 環境と方法

### 2.1 版と置き場所

| オラクル | 版 | 取得元と置き場所 |
|---|---|---|
| JSDoc | jsdoc 4.0.4（npm の latest は 4.0.5）。jsdoc 4.0.4 が依存する catharsis 0.9.0 を使った。比較用に catharsis 0.11.0 も導入 | `npm install --ignore-scripts`（ホストの `cage` 経由）。`.../scratchpad/oracles/jsdoc/pkg/` |
| Closure Compiler | `com.google.javascript:closure-compiler:v20261028`（Maven Central、SHA-1 一致を確認） | `.../scratchpad/oracles/closure/pkg/closure-compiler-v20261028.jar` |
| JSDuck | gem `jsduck-5.3.4`（最終の安定版、2013-10。SHA-256 が rubygems.org の値と一致） | gem をインストールせず、tar で展開して `lib/jsduck/type_parser.rb` だけを読み込んだ。`.../scratchpad/oracles/jsduck/pkg/src/` |
| TypeScript | 5.6.3（導入済みのもの） | `.../scratchpad/ts-probe/pkg/node_modules/typescript` |

`.../scratchpad/` は `/private/tmp/claude-502/-Users-kuniwak-Documents-tdd-expt/25521dc2-c12c-4895-b4e8-424ca1732207/scratchpad/` の略である。
スクリプトは `.../scratchpad/oracles/scripts/` に置き、パッケージのパスを引数で渡して実行した。
実行環境は Node 26.13.0、OpenJDK 27.0.1、Ruby 4.0.9（ホスト）である。
JSDuck の型パーサは `strscan` しか読み込まないので、Ruby 4.0 でも `--disable-gems` で動いた【確認】。
Docker は使わなかった。

### 2.2 受理の判定方法

各オラクルについて、次の条件を受理とした。

- **catharsis**：`catharsis.parse(入力, {jsdoc: true, useCache: false})` が例外を投げない。
  オプションは jsdoc 4.0.4 の `lib/jsdoc/tag/type.js` の呼び出しと同じにした。
- **Closure**：`/** @param {入力} x */\nfunction f(x) {}` を `WHITESPACE_ONLY` でコンパイルし、エラーと警告が 0 件で、`JSDocInfo.getParameterType("x")` が得られる。
  警告を出すため、診断グループ `checkTypes`、`nonStandardJsDocs`、`jsdocMissingType` を WARNING にした（これをしないと「Bad type annotation」が出ない【確認】）。
  `@type` の文脈も試したが、`@type` は最上位の `...T` と `T=` を拒否する（2.3 節）。
- **JSDuck**：`JsDuck::TypeParser#parse(入力)` が真を返す。
  名前の解決を飛ばすため、すべての名前を既知とみなす（`ignore?` が常に真）の代用の relations を渡した。
- **TypeScript**：`/** @type {入力} */\nvar x;` を `ScriptKind.JS` で `createSourceFile` し、`jsDocDiagnostics` と `parseDiagnostics` が空で、かつ `typeExpression.type` の範囲が入力全体（前後の空白を除く）を覆う。

### 2.3 判定方法についての確認事項

- jsdoc が catharsis を使っていることを、jsdoc 4.0.4 のソースで確かめた【確認】。
  `lib/jsdoc/tag/type.js` の `parseTypeExpression` が `catharsis.parse(tagInfo.typeExpression, {jsdoc: true, useCache: false})` を呼ぶ。
  その前段の `extractTypeExpression` は、波括弧の対応をとって `{…}` の中身を取り出し、前後の空白を除き、`\{` と `\}` を戻すだけである。
  今回の入力については、文字列をそのまま catharsis に渡すのと同じになる【確認：ソースの読解】。
- catharsis 0.9.0 と 0.11.0 は、今回の全入力（約 200 件）で受理と木が一致した。違いはエラーメッセージだけだった【確認】。
- Closure の公開 API `JsDocInfoParser.parseTypeString(String)` は、入力の末尾まで読んだかを確かめない【確認】。
  例えば `number foo` に対して `STRINGLIT:number` を返す。
  オラクルには使えないので、コンパイルして診断を見る方法にした。
- Closure は、`@type` の文脈では最上位の `...number` と `number=` を拒否し、`@param` の文脈では受理した【確認】。
  試した約 200 件のうち、`@type` と `@param` で結果が違ったのはこの種類だけで、`@type` だけが受理する入力はなかった。
  そこで `@param` の文脈を採った。
- JSDuck の `TypeParser` は、最上位の `number=` を拒否する【確認】。
  ただし JSDuck 本体では、タグの解析（`doc/standard_tag_parser.rb` の `typedef`）が末尾の `=` を取り除いてから型を検証する【確認：ソースの読解】。
  本体と同じ扱いにするなら、ハーネスで末尾の `=` を外してから渡すことになる。
  以下の表は `TypeParser` 単体の結果である。
- JSDuck の `TypeParser` は、名前を `[a-zA-Z0-9_]+` に限る【確認：ソース】。
  `$` や `a$b` を拒否した【確認】。
  生成器の識別子に `$` を含めると、JSDuck だけが拒否する入力になる。

## 3. 各オラクルが返すもの（調べること 1）

### 3.1 JSDoc（catharsis）

構文木（JSON）を返す【確認】。
ノードの種類は `NameExpression`、`TypeUnion`、`TypeApplication`、`RecordType`／`FieldType`、`FunctionType`、`AllLiteral`、`UnknownLiteral`、`NullLiteral`、`UndefinedLiteral` である。

射影にかかわる性質は次のとおり【確認】。

- 名前パスを分解しない。`myNamespace.MyClass`、`Person#say`、`module:foo/bar`、`chat."#channel"` は、どれも `NameExpression` 1 つで、名前の文字列全体を `name` に持つ。
- 前置と後置の `?` `!`、前置の `...`、後置の `=` は、ラップするノードではなく、ノードの属性（`nullable`、`repeatable`、`optional`）になる。
  `nullable=false` が `!` を表す。
  属性なので、`?number=` と `number?=` は同じ木になり、修飾の入れ子の順序は木から読めない。
- 括弧は残らない。`(number|boolean)` は `number|boolean` と同じ木になる。
  `(number)` は要素 1 個の `TypeUnion`、`()` は `elements=null` の `TypeUnion` になる（`()` を受理する）。
- 後置の `[]` は `Array` への型適用になる。`MyClass[]` は `Array.<MyClass>` と同じ木である。
  根のノードにだけ元の文字列（`typeExpression`）が付くので、入れ子の位置では区別できない。
- `.<>` と `<>` は同じ木になる。

### 3.2 Closure Compiler

Rhino の `Node` の木を返す【確認】。
ノードは `STRINGLIT`（名前）、`PIPE`（和型）、`BLOCK`（型引数の並び）、`LC`／`LB`／`COLON`／`STRING_KEY`（レコード）、`QMARK`、`BANG`、`ITER_REST`（`...`）、`EQUALS`（`=`）、`STAR`、`FUNCTION`／`PARAM_LIST`／`THIS`／`NEW`／`EMPTY`（関数型）、`TYPEOF` である。

射影にかかわる性質は次のとおり【確認】。

- 名前の字句が広い。
  `.`、`#`、`~`、`"`、`/`、数字、末尾の `...` を含む文字の並びを、1 つの `STRINGLIT` として受理する。
  例：`chat."#channel"`、`"blah"`、`42`、`Ext.Element/Object`、`String...`、`a.`、`.a`、`"a`、`Foo-bar` はどれも名前 1 つとして受理された。
- 前置と後置の `?`、`!` は、どちらも同じ `QMARK`、`BANG` になる。
- 括弧は残らない。`.<>` と `<>` は同じ木になる。
- `[]`（配列の後置）と `module:`、`external:`、`event:` は受理しない。

### 3.3 JSDuck

`TypeParser#parse` は真偽値を返し、成功したときは `out` に HTML（型名をリンクに置き換えた入力文字列）を入れる【確認：ソースと実行】。
ソースの冒頭のコメントも「Validates the syntax of type definitions.」と書いている。
**構文木は返さない。**

代替として、次の 2 つを確かめた。

- **受理と拒否だけを使う**：可能である。ただし段階 31〜34 で構文木を持つオラクルが「型名」の木しか返さないので、5 章と 6 章の問題が残る。
- **呼び出しの記録から木を作る**：`TypeParser` は予測型の再帰下降で、走査位置を戻さない【確認：ソース】。
  そこで Ruby の `TracePoint` で、文法規則に当たる 13 個の private メソッドの呼び出しと戻りを記録し、走査位置の範囲と戻り値を付けた呼び出しの木を作った。
  記録しながらの解析結果が、記録しない解析結果と全入力で一致することを確かめた【確認】。
  例：`Boolean/"top"/"bottom"` は `(alteration_type type_name:"Boolean" string_literal:"\"top\"" string_literal:"\"bottom\"")`、`function(?string=, number=)` は `(function_type (function_type_arguments (ftype_arg:"?string=" (null_type:"?string" type_name:"string")) (ftype_arg:"number=" …)))` になった。
  ただし、`?` `!` `[]` と型名、レコードのキー、`this:`／`new:` は、別のメソッド呼び出しにならず、呼び出しの範囲の文字列に含まれるだけである。
  射影では、その範囲の文字列を正規表現で切り分ける必要がある【確認：記録の形】。

### 3.4 TypeScript

`JSDocTypeExpression` の下に TypeScript の AST を返す【確認】。
`SyntaxKind` の名前を表示するとき、別名の値（`FirstNode` は `QualifiedName`、`FirstLiteralToken` は `NumericLiteral`、`LastTypeNode` は `ImportType`）が出るので注意がいる。

射影にかかわる性質は次のとおり【確認】。

- 名前パスの `.` は `QualifiedName` に分解する。`#`、`~`、`external:`、引用符付きメンバ名は拒否する。
- `module:` で始まる入力は、子のない `JSDocNamepathType` になる（`module:foo/bar.event:MyEvent` も受理）。中身はソースの範囲からしか分からない。
- 前置と後置の `?`、`!` は `JSDocNullableType`、`JSDocNonNullableType` で、`postfix` フラグで区別する。入れ子の順序が木に残る。
- 括弧は `ParenthesizedType` として残る。`[]` は `ArrayType`、`.<>` と `<>` はどちらも `TypeReference` の型引数になる。
- 構文の診断を出さずに受理する入力が多い。`Array.<>`、`Array.<string,>`、`{a: number,}`、`function(string,)`、`??number`、`?!number`、`|a`、`[]`（タプル）、`#a` を受理した。

## 4. 段階ごとの受理（調べること 2）

### 4.1 表

列は catharsis（JSDoc）、Closure（`@param` の文脈）、JSDuck（`TypeParser` 単体）、TypeScript である。
○は受理、×は拒否、括弧の中は木の概形である。
「有効」の列は、その段階で有効なオラクル $O_k$ のいずれかが受理したかを示す。

| 段階 | 入力 | catharsis | Closure | JSDuck | TypeScript | 有効 |
|---|---|---|---|---|---|---|
| 1 | `boolean` | ○ Name | ○ STRINGLIT | ○ type_name | ○ BooleanKeyword | ○ |
| 2 | `myNamespace.MyClass` | ○ Name（文字列 1 つ） | ○ STRINGLIT（1 つ） | ○ type_name（1 つ） | ○ TypeReference(QualifiedName) | ○ |
| 3 | `number\|boolean` | ○ TypeUnion | ○ PIPE | ○ alteration_type | ○ UnionType | ○ |
| 4 | `(number\|boolean)` | ○ TypeUnion（括弧なし） | ○ PIPE（括弧なし） | ○ union_type(alteration_type) | ○ ParenthesizedType(UnionType) | ○ |
| 5 | `Object.<string, number>` | ○ TypeApplication | ○ STRINGLIT(BLOCK) | ○ type_name(type_arguments) | ○ TypeReference + 型引数 | ○ |
| 6 | `MyClass[]` | ○ TypeApplication(Array, MyClass) | × | ○ null_type | ○ ArrayType | ○ |
| 7 | `{a: number, b: string, c}` | ○ RecordType | ○ LC(LB(COLON…)) | ○ record_type | ○ TypeLiteral | ○ |
| 8 | `*` | ○ AllLiteral | ○ STAR | ○ type_name:"*" | ○ JSDocAllType | ○ |
| 9 | `?number` | ○ Name nullable=true | ○ QMARK | ○ null_type | ○ JSDocNullableType | ○ |
| 10 | `!number` | ○ Name nullable=false | ○ BANG | ○ null_type | ○ JSDocNonNullableType | ○ |
| 11 | `...number` | ○ Name repeatable=true | ○ ITER_REST（`@type` では ×） | ○ varargs_type | ○ JSDocVariadicType | ○ |
| 12 | `number=` | ○ Name optional=true | ○ EQUALS（`@type` では ×） | ×（本体はタグ側で `=` を外す） | ○ JSDocOptionalType | ○ |
| 13 | `MyConstructor#instanceMember` | ○ Name（1 つ） | ○ STRINGLIT（1 つ） | × | × | ○ |
| 14 | `MyConstructor~innerMember` | ○ Name（1 つ） | ○ STRINGLIT（1 つ） | × | × | ○ |
| 15 | `module:foo/bar` | ○ Name（1 つ） | × | × | ○ JSDocNamepathType（子なし） | ○ |
| 16 | `external:String` | ○ Name（1 つ） | × | × | × | ○ |
| 17 | `module:foo/bar.event:MyEvent` | ○ Name（1 つ） | × | × | ○ JSDocNamepathType | ○ |
| 17 | `owner.event:Member` | ○ Name（1 つ） | × | × | × | ○ |
| 17 | `event:Member` | ○ Name（1 つ） | × | × | × | ○ |
| 18 | `chat."#channel"` | ○ Name（1 つ） | ○ STRINGLIT（1 つ） | × | × | ○ |
| 18 | `chat."#channel".open` | ○ Name（1 つ） | ○ STRINGLIT（1 つ） | × | × | ○ |
| 19 | `chat."#channel"."say-\"hello\""` | ○ Name（1 つ） | ○ STRINGLIT（1 つ） | × | × | ○ |
| 20 | `Object<string, number>` | ○ TypeApplication | ○ STRINGLIT(BLOCK) | × | ○ TypeReference + 型引数 | ○ |
| 21 | `(number,boolean)` | × | × | × | × | **×** |
| 21 | `number,boolean` | × | × | × | × | **×** |
| 22 | `(number\|\|boolean)` | × | × | × | × | **×** |
| 22 | `number\|\|boolean` | × | × | × | × | **×** |
| 23 | `number?` | ○ Name nullable=true | ○ QMARK | × | ○ JSDocNullableType(postfix) | ○ |
| 24 | `Object!` | ○ Name nullable=false | ○ BANG | × | ○ JSDocNonNullableType(postfix) | ○ |
| 25 | `function(string, boolean)` | ○ FunctionType | ○ FUNCTION(PARAM_LIST, EMPTY) | ○ function_type | ○ JSDocFunctionType | ○ |
| 25 | `function()` | ○ FunctionType params=[] | ○ FUNCTION(EMPTY) | ○ | ○ | ○ |
| 26 | `function(): number` | ○ FunctionType result | ○ FUNCTION(STRINGLIT) | ○ | ○ | ○ |
| 27 | `function(this:goog.ui.Menu, string)` | ○ FunctionType this= | ○ FUNCTION(THIS, PARAM_LIST) | ○ | ○ Parameter 名 `this` | ○ |
| 28 | `function(new:goog.ui.Menu, string)` | ○ FunctionType new= | ○ FUNCTION(NEW, PARAM_LIST) | ○ | ○ Parameter 名 `new` | ○ |
| 29 | `typeof ns` | × | ○ TYPEOF | × | ○ TypeQuery | ○ |
| 30 | `?` | ○ UnknownLiteral | ○ QMARK | × | ○ JSDocUnknownType | ○ |
| 31 | `"blah"` | ○ **Name** `"blah"` | ○ **STRINGLIT** `"blah"` | ○ string_literal | ○ LiteralType(StringLiteral) | ○ |
| 32 | `42` | ○ **Name** `42` | ○ **STRINGLIT** `42` | ○ number_literal | ○ LiteralType(NumericLiteral) | ○ |
| 33 | `Ext.Element/Object` | ○ **Name**（1 つ） | ○ **STRINGLIT**（1 つ） | ○ alteration_type | × | ○ |
| 33 | `Boolean/"top"/"bottom"` | ○ **Name**（1 つ） | ○ **STRINGLIT**（1 つ） | ○ alteration_type | × | ○ |
| 34 | `String...` | × | ○ **STRINGLIT** `String...` | ○ varargs_type | × | ○ |
| 34 | `String[]/Number[]...` | × | × | ○ | × | ○ |
| 35 | `{ [x: string]: number }` | × | × | × | ○ TypeLiteral(IndexSignature) | ○ |
| 36 | `(s: string, b: boolean) => number` | × | × | × | ○ FunctionType | ○ |
| 36 | `() => string` | × | × | × | ○ FunctionType | ○ |
| 37 | `function` | ○ **FunctionType params=[]** | × | ○ type_name | ○ TypeReference(function) | ○ |
| 38 | `import("./types").Pet` | × | ×（「Import in typedef is not supported」） | × | ○ ImportType | ○ |
| 39 | `{ prop1: string, prop2: string, prop3?: number }` | × | × | × | ○ PropertySignature[?] | ○ |
| 40 | `(data: string, index?: number) => boolean` | × | × | × | ○ Parameter[?] | ○ |
| 41 | `{ serious(): string }` | ○ **RecordType、キー名 `serious()`** | × | × | ○ MethodSignature | ○ |
| 42 | `{new(...args: any[]): object}` | × | × | × | ○ ConstructSignature | ○ |
| 43 | `(...x: T[]) => U` | × | × | × | ○ Parameter[...] | ○ |

太字は、段階の構文の意味と違う構造の木（5 章）である。

### 4.2 除外候補の判定

| 段階 | $O_k$ | 受理したオラクル | 判定 |
|---|---|---|---|
| 17 `event:` | JSDoc | catharsis（最小の変種 `event:Member`、`owner.event:Member` も受理） | 残す |
| 18 引用符付きメンバ名 | JSDoc | catharsis | 残す |
| 19 そのエスケープ | JSDoc | catharsis | 残す |
| 21 和型の `,` | JSDoc、Closure | なし（JSDuck、TypeScript も拒否。Closure は `@type` と `@param` の両方で拒否） | **外す** |
| 22 和型の `\|\|` | JSDoc、Closure | なし（同上） | **外す** |
| 37 括弧のない `function` | 4 つすべて | catharsis、JSDuck、TypeScript（Closure だけが拒否） | 残す |

`stages-v2.md` 6.5 節の【推測】（段階 37 を受理するのは TypeScript だけ）は外れた。
catharsis は `function` を受理し、引数 0 個の関数型の木を返した【確認】。

### 4.3 段階の組み合わせについて分かったこと

生成器は「段階 $k$ までの要素を組み合わせた入力」を作るので、組み合わせの受理も確かめた【確認】。

- catharsis は、`[]` を名前の後ろにしか付けられない。`Array.<string>[]`、`{a: number}[]`、`(number|string)[]` は拒否した。
  これらを受理するのは JSDuck と TypeScript だけなので、正しい入力になるのは段階 31 以降である。
- catharsis は、多くの位置で空白を許さない。`? number`、`number []`、`number ?`、`number =`、`... number`、`myNamespace . MyClass`、`Array .<string>`、`typeof  ns` を拒否した。
  空白を許したのは、`|` の前後、`.<` の後と `>` の前、カンマの後、レコードの `:` の前後、`function` と `(` の間だった。
- catharsis は、`!number?`、`?number?` のような前置と後置の重ね掛けを拒否し、`?number=`、`...number=`、`...?number` は受理した。
- Closure は、レコードのキーの重複（`{a: number, a: string}`）を「Duplicate record field」として拒否した。他の 3 つは受理した。

## 5. 未導入の構文のラベルの混入（調べること 3）

### 5.1 段階 1 と矛盾する例

識別子 1 つだけの入力に、型名以外のノードを返した例は次のとおりである【確認】。

| 入力 | catharsis | TypeScript | 射影で型名に戻せるか |
|---|---|---|---|
| `Function`、`function` | `FunctionType params=[]`（段階 25 の構造） | `TypeReference`（名前） | catharsis は戻せない。`function()` と同じ木で、入れ子の位置では元の文字列が残らない |
| `null` | `NullLiteral` | `LiteralType(NullKeyword)` | 戻せる（文字列が決まっている） |
| `undefined` | `UndefinedLiteral` | `UndefinedKeyword` | 戻せる |
| `true`、`false` | `NameExpression` + `reservedWord=true` | `LiteralType(TrueKeyword)`（リテラル型。段階 31〜32 の系統） | 戻せる |
| `void`、`const`、`this`、`new`、`typeof` | `NameExpression` + `reservedWord=true` | `VoidKeyword`、`TypeReference`、`ThisType`、拒否、拒否 | 戻せる（拒否は許容集合に入らないだけ） |
| `boolean`、`number`、`string`、`any`、`never`、`unknown`、`object`、`symbol`、`bigint` | `NameExpression` | 各キーワードのノード | 戻せる |
| `module` | `NameExpression` | `JSDocNamepathType`（段階 15 の構造、子なし） | 戻せる（ソースの範囲の文字列を使う） |
| `keyof` | `NameExpression` | 拒否（`TypeOperator` の途中） | 該当なし |

Closure と JSDuck は、上のどれも型名として返した【確認】。
ただし JSDuck の `TypeParser` は `function(` で始まるかを先読みするので、`function` の直後に空白を挟んだ `function (string)` を、型名 `function` の後の余りとして拒否した【確認】。

段階 1 の時点で有効なのは catharsis だけである。
したがって、生成器が段階 1 の識別子として `Function` か `function` を出すと、許容集合は「引数 0 個の関数型」だけになり、段階 1 の説明と矛盾する。

### 5.2 段階の意味と違う構造の木

識別子以外にも、その段階の構文要素の意味と違う構造の木が出た【確認】。

- 段階 31〜34：catharsis と Closure は、文字列リテラル、数値リテラル、`/` 区切りの和型、後置の `...` を、型名 1 つとして返す（4.1 節の表の太字）。
  有効なオラクルのうち、この段階の構造を表す木を返すのは JSDuck だけで、その JSDuck は木を返さない（3.3 節）。
- 段階 6：catharsis の `MyClass[]` は `Array.<MyClass>` と同じ木（段階 5 の構造）である。段階 6 で有効なのは catharsis だけなので、共通の木で配列と型適用を別のラベルにすると、段階 6 の許容集合に配列のラベルを持つ木が入らない。
- 段階 4：catharsis の `(number)` は要素 1 個の和型になる。
- 段階 41：catharsis は `{ serious(): string }` を、キー名が `serious()` のレコードとして受理する。
- 段階 17：TypeScript は `module:foo/bar.event:MyEvent` を子のない `JSDocNamepathType` として受理する（段階 35 以降で許容集合に入る）。

### 5.3 不正な入力の集合 $R$ が小さくなること

$R$ は 4 つのオラクルのすべてが拒否する入力なので、最も緩いオラクルで決まる。
名前を少し壊した入力を試すと、Closure は `a.`、`.a`、`a..b`、`a#`、`a~`、`"a`、`a"`、`a/`、`/a`、`...`、`typeof 1` を受理し、catharsis は `a:b`、`@a`、`a-` を、TypeScript は `#a`、`|a`、`[]`、`module:`、`?=` を受理した【確認】。
`R` に入ったのは、`a.<b`、`a<b>>`、`{a`、`a}`、`function(`、`a|`、`a[`、`(a`、`a,b`、`a b c` などの、括弧の対応か区切り記号の欠けた入力だった【確認】。
名前パスの段階（2、13〜19）では、不正な入力として使える変異がかなり少なくなる【推測：変異の種類しだい】。

## 6. 共通の木のラベル集合の草案（調べること 4）

### 6.1 方針

依頼の前提どおり、別記法は同じラベルにまとめる。
それに加えて、4 章と 5 章の結果から次の 3 つの方針を提案する。

1. **名前パスは葉 1 つにする。**
   catharsis と Closure と JSDuck は名前パスを分解しないので、分解した木を共通の木にすると、射影の中に名前パスのパーサを書くことになる。
   それはオラクルではなく自作の文法で採点することに当たる。
   名前パス（段階 2、13〜19）は、空白を除いた元の文字列を値に持つ葉 `Name` とする。
2. **括弧のノードを置かない。**
   catharsis と Closure は括弧を残さない。
   TypeScript の `ParenthesizedType` は子に置き換え、catharsis の要素 1 個の和型はその要素に置き換える。
3. **配列の後置 `[]` は `Array` への型適用として表す。**
   catharsis は区別できない（3.1 節）。
   TypeScript の `ArrayType(T)` と JSDuck の `[]` は `Apply(Name "Array", [T])` に射影する。
   別のラベルにすると、段階 6 で有効な唯一のオラクル（catharsis）が配列のラベルを出せず、段階 6 の許容集合に正しい木が入らない。

### 6.2 ラベル

| ノードの種類 | 子の役割（順序付き） | 値 | 由来の段階 |
|---|---|---|---|
| `Name` | なし | 名前パスの文字列 | 1、2、13〜19、37（`function` を名前とする解釈） |
| `Union` | `member`（2 個以上） | なし | 3、4、33（`/`）、21、22（外す） |
| `Apply` | `base`、`arg`（1 個以上） | なし | 5、20、6（`[]`） |
| `Record` | `entry`（0 個以上） | なし | 7、35、39、41、42 |
| `Field` | `value`（0 または 1 個） | キー名、`optional`（真偽） | 7、39 |
| `IndexSig` | `key`、`value` | 添字の名前 | 35 |
| `MethodSig` | `param`（0 個以上）、`return`（0 または 1） | メソッド名 | 41 |
| `ConstructSig` | `param`（0 個以上）、`return` | なし | 42 |
| `All` | なし | なし | 8 |
| `Unknown` | なし | なし | 30 |
| `Nullable` | `operand` | なし | 9、23 |
| `NonNullable` | `operand` | なし | 10、24 |
| `Variadic` | `operand`（0 または 1 個） | なし | 11、34 |
| `Optional` | `operand` | なし | 12 |
| `Function` | `this`（0/1）、`new`（0/1）、`param`（0 個以上）、`return`（0/1） | なし | 25〜28、37（catharsis の解釈） |
| `Arrow` | `param`（0 個以上）、`return` | なし | 36 |
| `Param` | `type` | 名前、`optional`、`rest`（真偽） | 36、40、43（名前付きの引数）。名前のない引数は `Param` を置かず、型をそのまま `param` の子にする |
| `TypeOf` | `operand` | なし | 29 |
| `StringLit` | なし | 文字列の値 | 31 |
| `NumberLit` | なし | 数値の字句 | 32 |
| `Import` | `member`（0/1、`Name`） | パスの文字列 | 38 |

`Nullable`、`NonNullable`、`Variadic`、`Optional` の入れ子の順序は、catharsis からは読めない（3.1 節）。
そこで正規形の順序（外側から `Variadic` または `Optional`、次に `Nullable` または `NonNullable`、最も内側が被修飾の型）を決め、TypeScript と Closure の木も同じ順序に並べ替えて射影する案を提案する【推測：catharsis が受理する組み合わせ（4.3 節）ではこの順序で矛盾しない】。

### 6.3 射影が書けるか

| 要素 | catharsis | Closure | JSDuck（呼び出しの記録） | TypeScript |
|---|---|---|---|---|
| 名前、名前パス | ○ `name` をそのまま | ○ `STRINGLIT` をそのまま | ○ `type_name` の範囲の文字列 | ○ `QualifiedName` をソースの範囲で文字列に戻す。キーワードと `ThisType` も文字列で `Name` に。`JSDocNamepathType` はソースの範囲 |
| `null`、`undefined` | ○ 文字列が決まっているので `Name` に | ○ | ○ | ○ |
| `Function`、`function` | **×** `function()` と区別できない | ○ | ○ | ○ |
| 和型、括弧 | ○ | ○ | ○ `alteration_type` の子が 2 個以上なら `Union`、`union_type` は外す | ○ |
| 型適用 | ○ | ○ `STRINGLIT(BLOCK…)` | △ `type_name` の範囲から基底の名前を正規表現で切り出す | ○ |
| 配列 | ○（もともと `Apply`） | 受理しない | △ `null_type` の範囲の末尾の `[]` の数を数える | ○ |
| レコード、キーだけのエントリ | ○ | ○ | △ キー名は `rtype_item` の範囲から切り出す | ○ |
| 前置、後置の修飾 | △ 属性から正規形の順序で組み立てる | ○ 順序を並べ替える | △ 範囲の先頭の `?` `!` と末尾の `...` `=` を切り出す | ○ 順序を並べ替える |
| 関数型（`this:`、`new:`、戻り値） | ○ | ○（引数がないときは `PARAM_LIST` がない、戻り値がないときは `EMPTY`） | △ `this:`、`new:` は範囲の文字列から判定 | ○ 引数名が `this`、`new` の `Parameter` を役割に置き換える |
| `typeof`、`?`、`*` | ○ | ○ | 受理しない、または ○ | ○ |
| 文字列、数値リテラル | **×** 名前として返る（6.4 節） | **×** 名前として返る | ○ | ○ |
| `/` 区切りの和型、後置の `...` | **×** 名前として返る | **×** 名前として返る | ○ | 受理しない |
| 段階 35〜43 の構文 | 受理しない（41 は別解釈） | 受理しない | 受理しない | ○ |

○は木の構造だけで書ける、△は範囲の文字列を正規表現で切り分ければ書ける、×は書けないか、書いても意味の違う木になることを表す。
△と×はすべて実際の出力の形から判断した【確認：出力】が、射影そのものはまだ書いていない【推測：書ける】。

### 6.4 和集合の定義のままでは困ること

計画書 1.4 節の $A_k(x)$ は、有効なオラクルの木の射影の和集合である。
段階 31〜34 では、catharsis と Closure の木（型名 1 つ）と JSDuck の木（その段階の構造）が両方とも $A_k(x)$ に入る。
被験者が、段階 18 で引用符付きの名前を、段階 15 で `/` を含むモジュールパスを、名前の字句として受け入れていれば、`"blah"` や `Ext.Element/Object` を型名 1 つとして返すだけで段階 31、33 に合格しうる【推測】。
そうなると、段階 31〜34 は「新しい構文を実装したか」を測れなくなる。

対処として次の案がある。

- **案 A：最新の流派を優先する。**
  入力 $x$ について、生成器が出力する $\mathrm{use}(x)$ のうち最も後の段階の流派のオラクルが受理するなら、そのオラクルの木だけを $A_k(x)$ とする。
  受理しなければ、計画書どおり和集合にする。
  段階 31〜34 では JSDuck の木が使われる。
  ただし要求の単調性（1.4 節の性質 (i) の $A \subseteq A'$）は、$\mathrm{use}(x)$ が段階によらないので崩れない【推測：案 A の $A_k(x)$ は $k \ge \max \mathrm{use}(x)$ の範囲で $k$ によらない】。
- **案 B：名前の字句を射影で制限する。**
  catharsis と Closure の名前が、段階 2、13〜19 の名前パスの字句に合わないとき（先頭が引用符や数字、`/` を `module:` の外で含む、末尾が `...`）、その木を $A_k(x)$ から外す。
  これは射影の中に字句の規則を書くことになる。
- **案 C：段階 31〜34 では JSDuck だけをオラクルにする。**
  案 A の特別な場合である。

案 A が、計画書の形式（オラクルの木の射影で採点する）を最も保つ。

## 7. 結論（調べること 5）

### 7.1 使えるオラクル

- **catharsis（JSDoc）**：使える。木を返す。jsdoc 4.0.4 が実際に呼んでいる関数とオプションで呼べる。
  名前パスを分解しない、修飾が属性になる、`[]` と `.<>` を区別しない、`Function` を関数型にする、の 4 点を射影とラベル集合の側で吸収する必要がある。
- **Closure Compiler**：使える。木を返す。
  `parseTypeString` は末尾を確かめないので使えず、`@param` に埋め込んでコンパイルし、診断グループを有効にして警告を見る方法が要る。
  名前の字句が広すぎるので、受理の判定と $R$ の大きさに影響する。
- **JSDuck**：受理と拒否は使える。構文木は返さない。
  呼び出しの記録から木を作る方法は動いたが、型名、修飾、キー名などは範囲の文字列を切り分ける必要がある。
  段階 31〜34 の構造を表す木を返すのは JSDuck だけなので、木を作る方法を採るか、6.4 節の問題を別の方法で解く必要がある。
- **TypeScript**：使える。木を返す。
  受理の判定は、`jsDocDiagnostics` と `parseDiagnostics` が空で、型の範囲が入力全体を覆うこととする。
  構文の診断を出さずに受理する入力が多いので、$R$ を小さくする。

### 7.2 外すべき段階

段階 21 と段階 22 を外す。
段階 17、18、19、37 は残す。
$n = 41$ になる。

### 7.3 計画書と段階の文書の修正が必要な点

1. **1.2 節**：$n \in [37, 43]$ を $n = 41$ に確定できる（3.4 節の規則で後ろの流派を削らない場合）。
2. **1.3 節**：各オラクルの受理の判定方法（2.2 節）を書く。
   特に Closure の文脈（`@param`）と、JSDuck の末尾の `=` の扱い（`TypeParser` 単体か、本体と同じくタグ側で外すか）を決める必要がある。
3. **1.3 節**：「$T_o$ はそのツールの構文木の集合」は JSDuck に当てはまらない。
   JSDuck の $T_o$ を呼び出しの記録の木と定義するか、JSDuck を木のないオラクルとして扱う規則を加える。
4. **1.4 節**：$A_k(x)$ の定義に、6.4 節の問題への対処（案 A など）を入れる。
5. **付録 B（共通の木）**：6.1 節の 3 つの方針（名前パスは葉、括弧のノードなし、`[]` は `Array` への型適用）と、修飾の正規形の順序を決める。
6. **1.5 節（生成器）**：
   段階 1〜24 の識別子の語彙から `Function` と `function` を除く（5.1 節）。
   識別子は `[A-Za-z_][A-Za-z0-9_]*` に限る（JSDuck が `$` を拒否するため。段階 31 以降の組み合わせで問題になる）。
   空白を入れる位置は、その段階で有効なオラクルが受理する位置に限る（4.3 節）。要件 1 の検査で自動的に落ちるが、生成の効率に影響する。
   名前パスの段階では、$R$ に入る変異が少ない（5.3 節）。
7. **`stages-v2.md`**：6.5 節の【推測】（段階 37 を受理するのは TypeScript だけ）を訂正する。
   6.4 節と 2 章の基準 9（段階 1 から空白を許す）は、catharsis が多くの位置で空白を拒否する事実と食い違うので、「オラクルが許す位置に限る」と注記する。
8. **`stage-descriptions.md`**：段階 21、22 の行を外す。
   段階 6 の決まり（「その型の配列を表す」）は、共通の木で `Array` への型適用として採点されることと矛盾しない。

## 付録：スクリプトと生の出力

いずれも `/private/tmp/claude-502/-Users-kuniwak-Documents-tdd-expt/25521dc2-c12c-4895-b4e8-424ca1732207/scratchpad/oracles/` の下にある。

- スクリプト：`scripts/catharsis_probe.cjs`、`scripts/catharsis_raw.cjs`、`scripts/ClosureProbe.java`（`java -cp <jar> ClosureProbe.java <入力> [param]` で実行）、`scripts/jsduck_probe.rb`、`scripts/ts_probe.cjs`
- 入力：`scripts/inputs.tsv`（段階の例と識別子の変種）、`scripts/inputs2.tsv`（組み合わせ、空白、境界）、`scripts/inputs3.tsv`（壊した入力）
- 出力：`out_catharsis090_jsdoc.jsonl`、`out_catharsis011_jsdoc.jsonl`、`out_closure.tsv`（`@type`）、`out_closure_param.tsv`（`@param`）、`out_jsduck.jsonl`、`out_ts.jsonl`、`out2_*`、`out3_*`
