# jsdoctypeparser 機能追加段階一覧（草案）

## 0. この文書について

- 対象リポジトリ: jsdoctypeparser（ローカルクローン）
- 範囲: 最初のコミット `7c5d68a`（2013-04-05）から `e72343c`（2020-03-07）まで。`git log --reverse` の順で 388 コミット。
- 使ったもの: `git log` / `git show` / `git diff` などの読み取り系コマンドだけ。プロジェクトのコードやテストは実行していない。
- 表記:
  - 【確認】は差分（文法ファイルまたはテスト）を読んで確かめた事実。
  - 【推測】は差分から推した内容や、コミットメッセージ・コメントだけを根拠にした内容。
- 日付は author date。並びは `git log --reverse` の位相順に従う。例外として、`94483f2` は author date が 2018-11-02 だが、2019-04-04 に PR #49 で取り込まれたので TypeScript 系の後ろに置いている。

## 1. 文法実装の変遷（前提）

| 時期 | 実装 | 主なファイル | テスト |
|---|---|---|---|
| 2013-04〜2014-12 | 手書きの正規表現レキサ + ビルダ（以下「旧パーサ」） | `TypeLexer.js`, `TypeBuilder.js`（`6cc4981` 以降は `lib/` 下） | `test/tests/test_TypeBuilder.js`, `test_TypeLexer.js`（nodeunit、describe なしのフラットな 1 オブジェクト） |
| 2015-02〜2015-05 | PEG.js で全面書き直し（PR #10、ブランチ `peg`）。v1.2.0 の公開 API は `TransformForLegacy` を通して旧 AST を返す | `peg_src/jsdoctype.pegjs` | `test/test_Parser.js`（mocha、`var typeExprStr = '...'` 形式） |
| 2015-08 | 旧モジュールを削除し（`5637e80`、PR #18）、新 AST が公開 API になる（v2.0.0-alpha） | 同上 + `lib/parsing.js` | `tests/test_parsing.js` ほか |
| 2016-05 | 優先順位を直すために文法をほぼ書き直す（PR #37 "issue-34"） | 同上 | 同上 + `tests/fixtures/*`（`test_no_syntax_error.js`） |
| 2019〜2020 | TypeScript 構文の追加、引用符とエスケープの厳密化など（主な貢献者は Nathan Shively-Sanders、ExE Boss、Brett Zamir、Pelle Wessman） | 同上 | 同上 + `typescript-types` / `erring-typescript-types` フィクスチャ |

## 2. 判断基準

### 2.1 段階に含めるコミット

次のどちらかを満たすコミットを候補にした。

- パーサが受理する入力の集合が変わる（受理が増える、または拒否が増える）。
- 出力 AST のノード型、プロパティ名、構造、値の意味が変わる。

### 2.2 除外したコミット

次の種類は段階に含めない。

- リファクタリング（例: `1d5eab9`, `ef956bb`, `8e97a85`, `5d7c175`, `dc38dd1`, `6cbccbc`）。`6cbccbc` は空白文字クラス `[ \t\r\n ]` の末尾の文字を削除している。od で調べ、その文字が通常の空白（U+0020）であり集合が変わらないことを確かめた。
- 生成物 `peg_lib/` だけの変更。
- 依存更新、CI、lint、README、ドキュメント、バージョン番号の変更。
- publish（文字列化）、traverse、JSON schema、型定義（`a6efd4c`）だけの変更。
- 旧パーサの HTML 出力（`toHtml`）や `toString` の書式だけの変更。

### 2.3 まとめ方

- 「テストを先に追加するコミット（Expect ...）」と「実装コミット」の組は 1 段階にまとめた（例: `0397d24` + `668379e`）。
- 機能追加と直後のバグ修正（文法変更として連続し、同じ機能が対象）は 1 段階にまとめた（例: `7c599f2` + `4f45dd2`）。
- 同じ機能を同じ PR の中で段階的に作り直したコミット群は 1 段階にまとめた（例: `typeof` の `639e0fd` + `84f39dc` + `6f53104`）。
- 文法変更の間に別の文法変更が挟まる場合は、同じ系統のバグ修正でも別段階にした（例: 数値リテラル導入 `dba59fe` と、その修正 `a846998`）。

### 2.4 分け方

- 1 コミット（または 1 PR）に独立した複数の構文変更が入っている場合は分けた。分割した段階には「（分割）」と書いた。
  - `14093e2`: レコードキーの引用符とエスケープ／数値リテラルの拡張
  - PR #37 の `4d41df2`: 優先順位の再設計／`this:` と `new:` の排他化／`module:` パスのメンバ化
- 分割した段階の「テスト入力例」は、そのコミットの追加入力のうち当該段階に関係するものを、出現順に手作業で振り分けた。それ以外の段階は機械的に抽出した（2.5 節）。

### 2.5 テスト入力例の抽出規則（機械的）

- 段階に属するコミットを古い順に並べ、各コミットの差分のうち `test/` と `tests/` の追加行（`+`）を、git の差分ファイル順（パスのアルファベット順）に走査した。
- 対象にした行は次の 2 種類。
  - コードのテスト: `typeExprStr = '...'`、`setTypeString('...')`、`analize/analyze('...')`、`parse('...')` の文字列リテラル
  - `tests/fixtures/*`: 空行と `//` 行を除いた追加行。フィクスチャは `{...}` で囲まれた JSDoc 形式のまま載せた
- 先頭から最大 5 件を載せた。文字列は JS ソース上の表記のまま（エスケープを含む）。
- 新しい入力がなく、既存テストの期待値だけを変えたコミットは「（新規入力なし）」とした。

### 2.6 後方互換

「あり」は、それまで受理していた入力を拒否するようになった、または同じ入力に対する AST の形や値が変わったことを指す。拒否していた入力を受理するようになっただけの変更は「なし」とした。

## 3. 段階一覧

段階 0（初期一括）と段階 3（PEG 全面書き直し）は、多数の構文をまとめて含む「ブロック段階」。分割案は 4 章と 5 章に書いた。

| # | コミット（hash／日付／作者／メッセージ） | 追加・変更された構文 | 流派 | テスト入力例（最大5件） | 後方互換を壊したか | issue/PR |
|---|---|---|---|---|---|---|
| 0 | `7c5d68a` 2013-04-05 OrgaChem "Initial commit." | 旧パーサの全構文（4 章）: 型名、`Array.<T>`、`T[]`、union、record、`?`/`!` の前置と後置、`function(...)`、`...T`、`=`、`*`、`?`、`unknown`、`void`/`undefined`/`null` の正規化 | 混在（Closure 中心 + JSDoc の `T[]`） | `'boolean'`, `'Window'`, `'goog.ui.Menu'`, `'Array.<string>'`, `'Object.<string, number>'` | ―（初期） | ― |
| 1 | `7c599f2` 2013-04-19 OrgaChem "Support a module token"<br>`4f45dd2` 2013-04-19 OrgaChem "Fix a bug about a generic type with a module" | `module:foo/bar` namepath。前置・後置の `?` と組み合わせられる。`module:foo/bar.<string>` の generic も受理（`4f45dd2`） | JSDoc | `'module:foo/bar'`, `'?module:foo/bar'`, `'module:foo/bar?'`, `'module: foo/bar'`, `'module: foo/bar.js'` | **あり**【確認】`union.types[i]` が文字列から `{name}` オブジェクトに変わった（テストが `types[0]` から `types[0].name` に書き換えられている）。型名の正規表現から `/` が外れ、`foo/bar` は通常の型名として受理されなくなった | ― |
| 2 | `8373de9` 2014-11-04 Kuniwak "Fix parsing function(function(Function)) error" | `function` キーワードの判定を `[Ff]unction` から小文字の `function` だけに変更し、`function(Function)` が通るようにした | Closure | （新規入力なし） | **あり（推測）**【確認】正規表現の変更。【推測】大文字の `Function(...)` は関数型として解釈されなくなる | ― |
| 3 | PR #10（ブランチ `peg`）: `d2112a3` 2015-02-22 "Left recursion Hell"、`bfe55c0` "Re-design to avoid left recursions"、`eb3d0b7` "Support general expressions"、`1233d78` "Care whitespaces"、`56fc2ee` "Implement any type and unknown type"、`8d17e39` "Prior postfix unary operators"、`c727ffb`、`d4c3a5d`、`a68f38c`、`c0e1d95` "Make test pass"、`9c57885`（作者はすべて Kuniwak。2015-02-22〜05-10） | PEG による全面再実装と新 AST（NAME / MEMBER / UNION / GENERIC / RECORD / FUNCTION / OPTIONAL / NULLABLE / NOT_NULLABLE / VARIADIC / MODULE / ANY / UNKNOWN）。新しく入った構文: 括弧式を一般のオペランドとして扱う `(module:x).member`、`Generic .< T >` のような任意位置の空白、ネストした generic（5 章） | 混在 | `'TypeName'`, `'$'`, `'_'`, `'owner.Member'`, `'superOwner.owner.Member'` | **あり**【確認】AST が全面的に変わった（v1.2.0 では変換層で旧 AST を返し、`5637e80` で新 AST が公開された）。`module:foo/bar.<string>` は `module:foo/bar<string>` に変更された（`c0e1d95` の互換テストのコメント）。`function(string, ...[number])` は `...number` に変更された（互換テストの比較）。`unknown` と `void` の特別扱いがパーサから変換層へ移った | #10（マージ） |
| 4 | `0397d24` 2015-05-10 Kuniwak "Expect params with several modifiers are allowed"<br>`668379e` 2015-05-10 Kuniwak "Allow params with modifiers" | `function(this:T, p)`、`function(new:T, p)`、`function(new:N, this:T, p)`（修飾子と通常の引数の併用） | Closure | `'function(this:ThisObject, param1)'`, `'function(new:NewObject, param1)'`, `'function(new:NewObject, this:ThisObject, param1)'` | なし（受理の拡大）【確認】 | ― |
| 5 | `0e7b642` 2015-05-11 Kuniwak "Expect an instance member operator "#" and an inner member operator "~" to be enabled"<br>`9e60e6d` 2015-05-11 Kuniwak "Enable "~" and "#"" | `owner~inner`（INNER_MEMBER）、`owner#instance`（INSTANCE_MEMBER） | JSDoc | `'owner~innerMember'`, `'owner ~ innerMember'`, `'superOwner~owner~innerMember'`, `'superOwner~owner~innerMember='`, `'owner#instanceMember'` | 段階 3 と比べると「なし」。【確認】旧パーサは `#` を型名の文字として受け付けていた（正規表現 `[\w\s\.#$_]`）ので、旧パーサと比べると解釈が変わっている | #10 |
| 6 | `884a09f` 2015-08-05 Kuniwak "Support "external" syntax" | `external:Name`（EXTERNAL ノード） | JSDoc | `'external:string'`, `'external : String#rot13'` | なし | #19（マージ） |
| 7 | `429b13a` 2015-08-05 Kuniwak "Allow hyphens in type name context" | 型名に `-` を許す（`my-type`） | 不明（【推測】JSDoc） | `'my-type'` | なし | #20（マージ）。文法コメントに issue #15 |
| 8 | `dba59fe` 2015-08-05 Kuniwak "Support value types" | 数値リテラル（10 進、`0b`、`0o`、`0x`、負号）と `"..."` 文字列リテラルを型として扱う（NUMBER_VALUE / STRING_VALUE） | JSDuck（文法コメントに JSDuck wiki へのリンク） | `'0123456789'`, `'0.0'`, `'-0'`, `'0b01'`, `'0o01234567'` | なし | #21（マージ） |
| 9 | `495b316` 2015-08-05 Kuniwak "Support "/" union type operators" | `A/B` を union として扱う | JSDuck | `'LeftType/RightType'` | なし | #21 |
| 10 | `33168c1` 2015-08-05 Kuniwak "Remove RecordEntry#hasValue"<br>`318f94c` 2015-08-05 Kuniwak "CHange property names of FunctionNode" | AST のみ: RECORD_ENTRY から `hasValue` を削除。FUNCTION の `thisValue`/`newValue` を `this`/`new` に改名 | ―（AST のみ） | （新規入力なし） | **あり**【確認】 | #22（マージ） |
| 11 | `a004274` 2015-08-06 "Add meta info to Generic types"<br>`f390fbe` "Can get syntax types by the meta info for union types"<br>`20b0b8f` "Rename meta to SyntaxType"（作者はいずれも Kuniwak） | AST のみ: GENERIC に `meta.syntax`（ANGLE_BRACKET / ANGLE_BRACKET_WITH_DOT / SQUARE_BRACKET）、UNION に `meta.syntax`（PIPE / SLASH）を追加 | ―（AST のみ） | （新規入力なし） | なし（フィールド追加）【確認】。ただし deep-equal で比較するテストは書き換えが必要 | #27（マージ） |
| 12 | `18e1e78` 2015-08-23 Kuniwak "Fix bug about SyntaxError is caused by an unknown type with prefix operators" | `...?` のように前置演算子の後ろに unknown 型 `?` が来る形を受理する（前置演算子の解析を非貪欲に変更） | Closure | `'...?'` | なし（バグ修正で受理が拡大） | #29（マージ） |
| 13 | `a846998` 2015-08-23 Kuniwak "Fix parse errors about "..."" | 10 進リテラルを `[0-9.]+` から `[0-9]+("."[0-9]+)?` に厳密化した | JSDuck（段階 8 の修正） | `'...'`（SyntaxError を期待） | **あり**【確認】以前は `...` などが数値リテラルとして受理されていた | #31（マージ） |
| 14 | `793483b` 2015-08-26 Kuniwak "Support suffix variadic operators" | 後置可変長 `T...`。VARIADIC に `meta.syntax`（PREFIX_DOTS / SUFFIX_DOTS）を追加 | JSDuck | `'...PrefixVariadic'`, `'SuffixVariadic...'` | なし | #33（マージ） |
| 15 | （分割）PR #37: `2fc04e6` 2016-05-12 "Implement without infix operators and generics"、`aecdb7b` "Can parse Generic"、`127464d` "Support Union"、`346493f` "Rename"、`4d41df2` 2016-05-15 "Fix operator precedence"（作者はいずれも Kuniwak） | 演算子の優先順位を再設計した。`?string=` は Optional(Nullable) になる。`?!string` と `!?string` はエラー。`?=` は Optional(Unknown)。`Foo\|function():R?` は `Foo\|((function():R)?)` になる。関数の戻り値の型には後置演算子を付けられない。`external:` の後ろは namepath に限る | Closure（Closure Library の実例を根拠にしている） | 【手作業で分類】`'?='`, `'ParamType [ ] [ ]'`, `'string ='`, `'= string'`, `'? string'` | **あり**【確認】`?string=` の木の形が変わった（テストの期待値が書き換えられている）。`?!string` などが拒否されるようになった | #37（マージ、ブランチ名 issue-34） |
| 16 | `55f3836` 2016-05-13 Kuniwak "Variadic param can be placed at a last function param" | 可変長引数を関数引数の最後にだけ置けるようにした（`function(...T)`、`function(P, ...T)`） | Closure | `'function(...VariadicParam)'`, `'function(Param,...VariadicParam)'`, `'function(...VariadicParam, UnexpectedLastParam)'` | **あり**【確認】`function(...A, B)` がエラーになる | #37 |
| 17 | （分割）`02dfdd6` 2016-05-12 Kuniwak "This is a invalid case" + `4d41df2` の一部 | `this:` と `new:` を排他にした（両方を書くとエラー） | Closure（文法コメントで Closure Compiler の実装を参照） | 【手作業で分類】`'function(new:NewObject, this:ThisObject)'`, `'function(this:ThisObject, new:NewObject)'` | **あり**【確認】段階 4 で受理していた `function(new:N, this:T, p)` を拒否するようになった | #37 |
| 18 | `cfc1c21` 2016-05-14 Kuniwak "All tests are passed"（+ `4d41df2` の MemberName） | 引用符付きのレコードキー `{'quoted-key':T}` と `{"k":T}`。引用符付きのメンバ名 `owner."m"` / `owner.'m'`（`4d41df2` の文法にあり、テストはなし） | 不明 | `'{\'quoted-key\':ValueType}'` | なし | #37 |
| 19 | （分割）`7bb35d2` 2016-05-13 Kuniwak "Prepare to resolve issue-36" + `4d41df2` の一部 | `module:` の後ろを FILE_PATH ノードにし、`module:path/to/file.member` で `.` 以降をメンバとして解釈する。ファイルパスの文字から `.` を外した | JSDoc | 【手作業で分類】`'module:path/to/file'`, `'module : path/to/file'`, `'(module:path/to/file).member'`, `'module:path/to/file.member'` | **あり**【確認】MODULE の `path` が `value: FILE_PATH` になった。`module:path/to/file.js` の `.js` がメンバとして扱われる | #37（issue-36 はメッセージ中の名前だけ） |
| 20 | `3218aef` 2016-05-15 Kuniwak "Add a test for large type expression samples"<br>`52ff517` 2016-05-15 Kuniwak "Make test pass" | 式全体の前後の空白を許す。単一引用符の文字列リテラル `'...'`。数字で始まる非引用レコードキー（`[a-zA-Z0-9_$]+`）。いずれも実在の型サンプル（catharsis / closure-library / jsdoc / jsduck）を通すため | 不明（複数流派のサンプル） | `{!(number\|boolean)}`, `{!Object}`, `{!number\|!string}`, `{!{myNum: number}}`, `{"foo.bar.baz"}` | なし | #39（マージ） |
| 21 | `bd0faf4` 2016-05-15 Kuniwak "Add meta syntax to unary union type operators" | AST のみ: OPTIONAL / NULLABLE / NOT_NULLABLE に `meta.syntax`（前置／後置）を追加 | ―（AST のみ） | （新規入力なし） | なし（フィールド追加） | #40（マージ） |
| 22 | `af54bc7` 2016-05-15 Kuniwak "Add a NodeType.PARENTHESIS" | AST のみ: 括弧式を PARENTHESIS ノードとして残す | ―（AST のみ） | （新規入力なし） | **あり**【確認】これまで括弧は透過で、中身のノードがそのまま返っていた | #41（マージ、ブランチ名 issue-35） |
| 23 | `42b622e` 2016-05-16 Kuniwak "Support the top level "...*" shorthand syntax "...""<br>`32875f4` 2016-05-16 Kuniwak "Use variadic type expr group" | オペランドのない `...`（ONLY_DOTS）をトップレベルでも受理する。関数引数内の `...` は `4d41df2` で先に入っている（文法だけ確認、テストなし） | Closure（文法コメントで closure-library の base.js を参照） | `'...'` | なし（段階 13 では拒否していた入力を受理するようになった） | #46（マージ） |
| 24 | `c52d7b3` 2019-01-09 "Add typescript-types test fixture"、`639e0fd` "Second attempt at TypeQuery (typeof X)"、`84f39dc` "Parse `typeof expr` everywhere that I could find"、`6f53104` 2019-01-10 "Add QualifiedMemberName and make TypeQueryNode use it"（作者はいずれも Nathan Shively-Sanders） | `typeof X` / `typeof a.b`（TYPE_QUERY。最終的にオペランドは QualifiedMemberName に限定） | TypeScript | `{number}`, `{typeof A}`, `{typeof}`, `{X<typeof>}`, `{X<typeof A>}` | なし【推測】`typeof` 単独は引き続き型名として通る（フィクスチャで受理を期待している） | #51（マージ） |
| 25 | `5cb4b0a` 2019-01-10 "Import types basically work"、`ec8d0eb` "Move ImportTypeExpr into Namepath parsing"（作者は Nathan Shively-Sanders） | `import("x")` と、それに続く `.T` のメンバアクセス（IMPORT） | TypeScript | `{import("x")}`, `{import("./x")}`, `{import("../x")}`, `{import("x").T}`, `{import("x").T.U}` | なし | #51 |
| 26 | `d002641` 2019-03-28 Nathan Shively-Sanders "Parse arrow functions" | アロー関数型 `(x: T) => U`、`() => U`、`new (x: T) => U`、`(...x: T[]) => U`（ARROW、NAMED_PARAMETER） | TypeScript | `{(x: *) => *}`, `{(x: number) => string}`, `{(x: number, y: string, z: Class) => string}`, `{() => string}`, `{function(): () => string}` | なし | #51 |
| 27 | `94483f2` 2018-11-02（取り込みは 2019-04-04）Brett Zamir "Fix: Allow and report `event:` prefix within `ModulePathExpr` and `NamepathExpr` …" | namepath と module パスのメンバ名に `event:` 接頭辞（`owner.event:Member`）。AST に `hasEventPrefix` を追加 | JSDoc | `'module:path/to/file.event:member'`, `'owner.event:Member'`, `'module:foo/bar#abc'`, `'module:foo/bar#event:abc'` | なし（フィールド追加） | fixes #47、#49（マージ） |
| 28 | `0a6cd8b` 2019-06-04 ExE Boss "feat: Add support for TypeScript tuple types (#62)" | タプル `[A, B]`、`[]`、末尾の可変長 `[A, ...B]`（TUPLE） | TypeScript | `{[]}`, `{[x]}`, `{[it, needs, to, be]}`, `{[ tuple, with, spaces ]}`, `{[][]}` | なし | #62 |
| 29 | `841a26e` 2019-06-15 ExE Boss "feat: Add support for TypeScript key query (`keyof X`) types (#65)" | `keyof X`（KEY_QUERY） | TypeScript | `{keyof A}`, `{keyof}`, `{X<keyof>}`, `{X<keyof A>}`, `{(keyof X)<A>}` | なし | #65 |
| 30 | `2e7f702` 2019-06-14 Brett Zamir "Fix/Enhancement: Preserve quote style information … strip extra backslash …" | 文字列リテラルで `\\` を `\` に戻す。STRING_VALUE に `quoteStyle`（single / double）を追加 | 不明（文字列リテラルそのものは JSDuck 由来） | `'"\\string with\\ \\"escapes\\\\"'`, `'"string with "unescaped quote"'`, `'"string with \\\\"unescaped quote"'`, `'"\\Odd count backslash …\\."'`（publishing）, `'"\\\\Even count …\\\\"'`（publishing） | **あり**【確認】`\\` を含む文字列の `string` 値が変わる | #70（マージ） |
| 31 | `bfed2b6` 2019-06-14 Brett Zamir "Fix/enhancement: Support preserving quote style of `MemberName` … Disallow unescaped backslash before quote …" | 引用符付きメンバ名でエスケープを扱う。MEMBER 系に `quoteStyle` を追加 | JSDoc（【推測】namepath の引用符付きメンバ） | `'owner."Mem.ber\\""'`, `'owner."Mem\\\\ber\\""'` | **あり**【確認】`[^"]*` からエスケープを考慮した規則に変わり、引用符直前の非エスケープ `\` が拒否される。名前の値も変わる | fixes #69、#71（マージ） |
| 32 | （分割）`14093e2` 2019-06-19 Brett Zamir "fix: disallow backslash in `RecordTypeExprEntryKey` … tighten unquoted `RecordTypeExprEntryKey` … feat: Preserve quote style …" のうちレコードキー部分 | レコードキーのエスケープと `quoteStyle`。非引用キーを JsIdentifier または符号なし 10 進数に限定 | 不明（【推測】Closure の record 型） | `'{"keyOnly"}'`, `"{'keyOnly'}"`, `'{"ke\\\\y\\Only\\""}'`, `'{"key"Only"}'`, `'{"key\\\\"Only"}'` | **あり**【確認】段階 20 で許した `0abc` のような非引用キーを拒否する | #78（マージ） |
| 33 | （分割）`14093e2` の数値リテラル部分 + `be9a258` 2019-06-26 Brett Zamir "feat: Liberalize `UnsignedDecimalNumberLiteralExpr` further to allow decimal with no leading digit …" | 10 進リテラルに `+` 符号、指数 `e[+-]N`、先頭の数字を省いた `.5` を追加 | 不明（値リテラル） | `'.0'`, `'+0'`, `'3e5'`, `'3e+5'`, `'3e-5'`（`14093e2` 側にテスト入力はない） | なし | #78 |
| 34 | `2c2688b` 2019-06-19 Brett Zamir "fix: allow quotes in `FilePathExpr` (for `module:"..."`) …" | `module:"path"` と `module:'path'`。FILE_PATH に `quoteStyle` を追加 | JSDoc | `'module:"path/to/file".event:member'`, `'module:"path\\\\to\\file\\"".event:member'`, `'module:"path/t"o/file".event:member'`, `'module:"path/t\\\\"o/file".event:member'`, `"module:'path/to/file'.event:member"` | なし（受理の拡大とフィールド追加） | #79（マージ） |
| 35 | `519e996` 2019-06-20 Brett Zamir "BREAKING CHANGE: `ExternalNameExpr` replace property `value` … accept `MemberName` in place of `NamepathExpr` …" | `external:"jQuery.fn"` のような引用符付き external 名。EXTERNAL の構造を `{name, quoteStyle}` に変更し、メンバは外側で包む。external の後ろを MemberName に限定 | JSDoc | `'external:"jQuery.fn"'`, `'external:"jQuery.fn".someMethod#event:abc'`, `'external : String#rot13'`（publishing）, `'external:"jQuery.fn"'`（publishing）, `'external:"jQuery.fn".someMethod#event:abc'`（publishing） | **あり**【確認】メッセージに BREAKING と明記され、AST の構造も変わっている | #80（マージ） |
| 36 | `10df9a7` 2019-07-15 Pelle Wessman "Parse TypeScript style optional keys (#82)" | 省略可能なレコードキー `{k?: T}`（値を OPTIONAL で包み、`SUFFIX_KEY_QUESTION_MARK` を付ける） | TypeScript | `{{ object?: string, key: string }}`, `'{myNum: number=}'`, `'{myNum?: number}'` | なし | #82 |
| 37 | `249135e` 2019-09-21 ExE Boss "feat: Add support for trailing commas in objects (#88)"<br>`d0b1c2b` 2019-10-04 Brett Zamir "Feature: Support trailing comma …" | 末尾カンマ。レコード（`249135e`）、関数引数、アロー引数、タプル（`d0b1c2b`）。可変長の後ろの末尾カンマは拒否 | TypeScript | `{{ object: 'with', trailing: 'comma', }}`, `{function(string, number, ...any[], ): any}`（拒否を期待）, `{(arg0: string, arg1: number, ...rest: any[], ) => any}`（拒否を期待）, `{[string, ...any, ]}`（拒否を期待）, `{( arrow: Function, with: TrailingComma, ) => string}` | なし | #88 |
| 38 | `0b79968` 2019-10-04 Brett Zamir "Add semi-colon separator (part of #87)" | レコードの区切りに `;` を使えるようにする | TypeScript | `{{ object: with; semicolon: separator }}`, `{{ object: with; semicolon: separators; }}` | なし | #87（一部） |
| 39 | `a663d0b` 2019-10-04 Brett Zamir "Line-break separator" | レコードの区切りに改行を使えるようにする | TypeScript | `{{ object: with \n linebreak: separator }}`, `{{ object: with \n linebreak: separators\n }}`, `{{ object: with, mixed: format; separator: markers\n including: newline }}` | なし | ―（【推測】#87 の続き） |
| 40 | `9dc5cdb` 2019-10-09 Brett Zamir "Breaking change: Restrict carriage returns in whitespace to a single optional return preceding a newline …" | 空白に含められる `\r` を `\r\n` の形だけに限定 | 不明 | `{{ object: with \t tab: separator }}`, `{{ object: with \r\t carriageReturnAndTab: separator }}`, `{{ object: with \r\r\n carriageReturnsAndNewline: separator }}`, `{{ object: with \n\r newlineCarriageReturn: separator }}`, `{{ object: with \t\r\t\r\n mixedWhitespace: separator }}`（いずれも `erring-typescript-types`） | **あり**【確認】 | ― |
| 41 | `5a8e7f0` 2019-11-06 Brett Zamir "BREAKING CHANGE: Return "ANY" type Node as part of empty variadic …" | AST のみ: オペランドのない `...` の `value` を `null` から `{type: ANY}` に変更 | ―（AST のみ） | （新規入力なし） | **あり**【確認】 | ― |

## 4. 段階 0（初期コミット `7c5d68a`）の内容と分割案

### 4.1 事実【確認】

- 最初のコミットで、手書きの `TypeLexer.js`（496 行）と `TypeBuilder.js`（1150 行）に、次の構文がまとめて入っている。
- テストは `test/test_TypeBuilder.js` と `test/test_TypeLexer.js`。どちらも describe のない nodeunit の 1 オブジェクトで、同じ 36 入力を同じ順に並べている。
- 出力はフラットな `TypeUnion` で、`types[]`（この時点では文字列）と、フラグ `optional` / `nullable` / `nonNullable` / `variable` / `all` / `unknown` を持つ。`?T` は `T|null`、`T=` は `T|undefined` のようにフラグへ正規化される。

テスト入力（出現順、全 36 件）:

1. `boolean`
2. `Window`
3. `goog.ui.Menu`
4. `Array.<string>`
5. `Object.<string, number>`
6. `String[]`
7. `(number|boolean)`
8. `number|boolean`
9. `{myNum}`
10. `{myNum: number, myObject}`
11. `Array.<{length}>`
12. `?number`
13. `goog.ui.Component?`
14. `!Object`
15. `Object!`
16. `Function`
17. `function()`
18. `function(string)`
19. `function(string, boolean)`
20. `function(): number`
21. `function(this:goog.ui.Menu, string)`
22. `function(new:goog.ui.Menu, string)`
23. `function(string, ...[number]): number`
24. `function(?string=, number=)`
25. `function(this:T,?,number):?`
26. `...number`
27. `=number`
28. `number=`
29. `Object|undefined`
30. `Object|void`
31. `*`
32. `?`
33. `unknown`
34. `Array.<a`（エラー）
35. `function(string:`（エラー）
36. `|string`（エラー）

テストにはないが、レキサの正規表現から読み取れる受理範囲:

- `Name<T>`（ドットなしの generic）。型名の直後の `<` を generic として扱い、型名末尾の `.` を取り除いている。
- 型名の文字に `/` と `#` を含められる（`[\w\s\.#\/$]+`）。
- 大文字の `Unknown` と `Function` もキーワードとして扱う。
- 名前の中の空白は除去される。

補足: `32fcabc`（2013-04-10）で `undefined` と `null` 単独のテストが追加されたが、パーサの変更はない。

### 4.2 分割案（確定ではない）

テストに describe がないので、テスト名と入力の並びから、次のように分ける案が考えられる。どれも初期コミット内での並べ替えなので、元の履歴に順序の根拠はない。

| 案の段階 | 内容 | 該当する入力番号 |
|---|---|---|
| 0a | 型名（単純名、ドット区切り名） | 1–3 |
| 0b | generic: `Array.<T>`、複数パラメータ、`T[]` | 4–6 |
| 0c | union（括弧あり／なし） | 7–8 |
| 0d | record 型（キーだけ、キー: 型）と generic 内の record | 9–11 |
| 0e | nullable `?T` / `T?`、non-nullable `!T` / `T!` | 12–15 |
| 0f | 関数型（引数、戻り値、`this:`、`new:`、`...[T]` 引数、修飾付き引数） | 16–25 |
| 0g | 可変長 `...T` | 26 |
| 0h | optional `=T` / `T=` と `undefined` / `void` の正規化 | 27–30 |
| 0i | all `*`、unknown `?` / `unknown` | 31–33 |
| 0j | 構文エラーの検出 | 34–36 |

ほかの切り方:

- 粗い切り方: 「名前と generic」「union と修飾子」「record」「function」の 4 段階。
- 0f をさらに分ける: 基本形／`this:` と `new:`／可変長と修飾付き引数。

## 5. 段階 3（PEG 全面書き直し、PR #10）の扱い

### 5.1 事実【確認】

- `peg` ブランチは旧パーサと並行して開発され、`5a814c9`（2015-05-11）でマージされた。
- ブランチ内の文法は次の順に育った。
  1. `d2112a3`: 型名、メンバ、union、`...T`、record、`G<T>` と `G.<T>`、`T[]`
  2. `eb3d0b7`: `module:`、括弧式、`=`、`?`、`!`、`function(...)`、`this:`、`new:`
  3. `1233d78`: 空白の扱い
  4. `56fc2ee`: `*` と `?`
  5. `8d17e39`: 後置演算子を優先
  6. `c0e1d95`: 非推奨の `=T`、`T?`、`T!`、キーだけの record
- テスト入力は旧パーサとほぼ重なる。新しく入ったのは次のもの。
  - 括弧式の後ろにメンバを付ける形 `(module:path/to/file.js).member`（`eb3d0b7`）
  - 演算子のまわりの任意の空白（`1233d78`、`1aa9f5d`）
  - 不正入力のテスト `Promise*Error` など（`73b6edc`）
- 旧パーサで受理されていたが仕様が変わったもの: `module:foo/bar.<string>`、`...[number]`、`unknown` と `void` の正規化。v1.2.0 では、`unknown` と `void` の正規化は変換層の `761a797`〜`1345aa9` で旧 AST に合わせていた。

### 5.2 扱いの案（確定ではない）

- 案 A: 書き直しを 1 段階（「AST を新形式に移行し、括弧式を一般化する」）として扱い、段階 4・5 だけを別段階にする。この表はこの案で数えている。
- 案 B: 実験のエージェントには「書き直し」という概念がないので、段階 3 を「AST 形式の変更（後方互換破壊）」と「括弧式・空白の一般化（新構文）」の 2 段階に分ける。
- 案 C: 実験では最初から新 AST を目標にし、段階 0 の時点で新 AST 形式を使う。こうすると段階 3 は「括弧式の一般化」と「`...[T]` と `module:x.<T>` の仕様変更」だけになる。ただし段階 1 の AST 変更（types が文字列からオブジェクトへ）も意味を失う。

## 6. 保留

| コミット | 内容 | 保留にした理由 |
|---|---|---|
| `32fcabc` 2013-04-10 OrgaChem "Add a test case" | `undefined` と `null` 単独のテストを追加 | パーサの変更がない。段階 0 の既存機能のテストを足しただけと考えられる |
| `6dd3a3f` 2013-04-12 OrgaChem "Add ENABLE_EXCEPTIONS flag" | 構文エラー時に unknown 型を返す代わりに例外を投げるフラグ（既定は off） | 受理集合は変わらないが、不正入力のときの出力が設定で変わる |
| `d5ca5cf` + `7f4624b` 2015-05-10 Kuniwak "Throw SyntaxError when parsing failed" | 新 API では不正入力で SyntaxError を投げる | 旧 API は unknown 型を返していた。エラーの扱いの仕様変更で、構文や AST の変更ではない |
| `761a797`〜`1345aa9` 2015-05-10 Kuniwak（TransformForLegacy で `undefined`/`null`/`void`/`unknown` を正規化） | 新パーサの出力を旧 AST に変換する層 | パーサ本体の変更ではない。v1.2.0 で旧 API の互換を保つための措置 |
| `5637e80` 2015-08-04 Kuniwak "Remove legacy modules"（PR #18、v2.0.0-alpha） | 旧パーサと変換層を削除し、新 AST が公開出力になった | 文法は変わらないが、公開 AST から見ると全面的な後方互換破壊。段階 3 の一部として扱うか、独立した段階にするかを決める必要がある |
| `e4fc4cc` → `01a84d5` 2015-08-05 Kuniwak "Support quoted expression …" → "Revert …" | `"*"` のような引用符付き式を括弧と同じに扱う変更を入れ、すぐに取り消した | 差し引きでは変化がない。「追加して取り消す」という履歴を実験で再現するかどうか |
| `8373de9`（段階 2） | `Function` 大文字の扱いの修正 | 段階に含めたが、テストがなく規模も小さい。段階 1 や段階 0 の修正として吸収する余地がある |
| `61732bc` 2019-06-19 Brett Zamir "BREAKING CHANGE: Rename exported `SyntaxError` to `JSDocTypeSyntaxError`" | 例外クラス名の変更 | 構文や AST は変わらない。API の後方互換破壊ではある |
| `dc38dd1` 2019-12-17 Brett Zamir "Refactoring: Remove unused `TopLevel` …" | 規則の順序の入れ替えと、Tuple の `?` の除去 | 【推測】受理集合は変わらない（`d0b1c2b` で entries の最後の要素が省略可能になっているので、`?` を外しても同じ）。厳密な等価性は確かめていない |

## 7. 集計

### 7.1 段階数

- 段階の総数: 42（段階 0 から 41）
  - ブロック段階（0 と 3）を除くと 40。
  - AST のみの段階（10, 11, 21, 22, 41）をさらに除くと、構文の段階は 35。
  - 4 章と 5 章の分割案を採ると増える。たとえば 4.2 節の 10 分割を採ると、総数は 42 − 1 + 10 = 51。

### 7.2 流派別の段階数

各段階に主な流派を 1 つ割り当てた。

| 流派 | 段階数 | 段階番号 |
|---|---|---|
| JSDoc | 8 | 1, 5, 6, 19, 27, 31, 34, 35 |
| Closure | 7 | 2, 4, 12, 15, 16, 17, 23 |
| JSDuck | 4 | 8, 9, 13, 14 |
| TypeScript | 9 | 24, 25, 26, 28, 29, 36, 37, 38, 39 |
| 混在（ブロック） | 2 | 0, 3 |
| 不明 | 7 | 7, 18, 20, 30, 32, 33, 40 |
| ―（AST のみ） | 5 | 10, 11, 21, 22, 41 |
| 計 | 42 | |

### 7.3 後方互換を壊した段階

16 段階: 1, 2（推測）, 3, 10, 13, 15, 16, 17, 19, 22, 30, 31, 32, 35, 40, 41

- 推測を含む段階 2 を除くと 15。
- ブロック段階 3 も除くと 14。
- このうち AST だけの破壊は 10, 22, 41。それ以外は受理集合の縮小、または AST の構造変更を伴う。

## 8. 実験設計上の注意（推測を含む）

- 後から入った構文の一部は、前の段階の判断を覆している。
  - 段階 4 で受理した `this:` と `new:` の併用を、段階 17 で拒否している。
  - 段階 20 で緩めた非引用レコードキーを、段階 32 で再び絞っている。
  - 段階 13 で拒否した `...` を、段階 23 で受理している。

  履歴に従う実験では、これらは「仕様変更の依頼」として段階に組み込まれる。
- 段階 15〜19（PR #37）は、作者が文法をほぼ書き直したうえで複数の仕様変更を一度に入れたもの。コミット単位では分けられないので、テストの差分に基づいて分割した。
- 段階 24〜26（PR #51）の TypeScript 系は、フィクスチャ（`test_no_syntax_error.js`）で「エラーにならないこと」だけを確かめるテストが中心。AST の期待値を持つテストは少ない（publishing と traversing のテストにある程度）。実験のテスト設計では補う必要があると考えられる。
