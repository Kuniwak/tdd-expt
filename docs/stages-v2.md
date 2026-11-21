# JSDoc 型式パーサ実験の段階一覧（v2：登場順＋ドキュメント出現順）

## 0. この文書について

- 目的: LLM エージェントに JSDoc 型式パーサをスクラッチから段階的に実装させる実験で使う「段階の一覧」。1 段階は「構文要素を 1 つ追加する依頼」に当たる。
- 作成規則: 依頼で事前に決められた規則 1〜5 に従った（規則そのものは変えていない）。規則の当てはめで迷ったところは 6 章に書いた。
- 表記:
  - 【確認】は一次資料（ページ本文、リポジトリ、Wayback Machine のスナップショット）を読んで確かめた事実。
  - 【推測】は資料から推した内容、または確かめていない内容。
- 調査日: 2026-11-21。各流派のドキュメントはこの日に取得した版を読んだ。TypeScript のページはサイトの HTML ではなく、生成元の Markdown（microsoft/TypeScript-Website の `v2` ブランチ、`packages/documentation/copy/en/javascript/JSDoc Reference.md`、frontmatter の permalink が `/docs/handbook/jsdoc-supported-types.html`）を読んだ。Closure wiki と JSDuck wiki は `raw.githubusercontent.com/wiki/...` の Markdown を読んだ。
- コードは実行していない。参照実装リポジトリ（jsdoctypeparser `e72343c`）は、旧案 `stages-draft.md` と試作 `admissible-set-trial.md` に抜き出されたテスト入力を通して使っただけで、今回は git コマンドを使っていない。
- オラクルは動かしていない。受理の可否はすべて「要確認」である（規則 4）。

## 1. 流派の登場年月と採用した順序（規則 1）

### 1.1 調査結果

| 流派 | 登場の根拠 | 年月 | 区分 | 根拠 URL |
|---|---|---|---|---|
| JSDoc（名前としての初出） | SourceForge のプロジェクト `jsdoc` の登録日時「Registered: 2001-07-06 11:48」。同じページの「Latest File Releases」に `jsdoc_parse-1.0`（July 7, 2001） | **2001-07** | 【確認】 | https://web.archive.org/web/20020227071618/http://sourceforge.net:80/projects/jsdoc （2002-02-27 のスナップショット）、https://sourceforge.net/projects/jsdoc/ （現在のページにも「Registered 2001-07-06」） |
| JSDoc（`{型}` 記法の初出） | jsdoc.sourceforge.net の 2003-01-24、2003-12-17、2004-04-29、2004-11-22 のスナップショットには `{型}` の記法の説明がない。2005-07-17 のスナップショットでは Tag Reference の `@param` に「A datatype indicator can be added between curly braces with this tag」と `@param {String} This is a string parameter` の例がある | **遅くとも 2005-07**（2004-11-22 より後） | 【確認】（スナップショット間の比較なので、正確な公開日は不明） | https://web.archive.org/web/20041122213953/http://jsdoc.sourceforge.net/ 、https://web.archive.org/web/20050717024352/http://jsdoc.sourceforge.net/ |
| JSDoc 3 | GitHub `jsdoc/jsdoc` の最初のコミット `bf9c65d`「first commit」が 2010-03-13。usejsdoc.org の最古のスナップショットは 2011-03-13。タグ `v3.0.0` の指すコミットは 2012-05-14 | **2010-03**（リポジトリ）／2011-03（サイト）／2012-05（3.0.0） | 【確認】 | https://github.com/jsdoc/jsdoc/commit/bf9c65d03d5c347900422dba5876c087ae38d3fc 、https://web.archive.org/web/20110313092950/http://usejsdoc.org/ |
| Closure Compiler | Google の公式ブログ「Introducing Closure Tools」が 2009-11-05。js-for-compiler ページの最古のスナップショット（2009-11-11）に「Type Expressions」の表（Type Name、Type Application `{Array.<string>}`、Type Union など）がある | **2009-11** | 【確認】 | https://developers.googleblog.com/2009/11/introducing-closure-tools.html 、https://web.archive.org/web/20091111133914/http://code.google.com/closure/compiler/docs/js-for-compiler.html |
| JSDuck | GitHub `senchalabs/jsduck` の最初のコミット `2c20a6f` が 2010-10-01。タグ `v0.1` の指すコミット（2010-12-27）の README に `@param {Object} config` の例がある。JSDuck 独自の記法（`/`、`[]`、後置 `...`）を検証する `lib/jsduck/type_parser.rb` を追加したコミット `44e480f` は 2011-07-21。Type-Definitions wiki ページの作成日は分からなかった（Wayback の最古は 2020-11-02） | **2010-10**（リポジトリ）／2010-12（`{型}` の例）／2011-07（独自記法のパーサ） | 【確認】。wiki ページの初出日は未確認 | https://github.com/senchalabs/jsduck/commit/2c20a6feaf5d4e631ce5f8c63536c94c26519b6c 、https://github.com/senchalabs/jsduck/commit/44e480f |
| TypeScript の JSDoc 型サポート | `src/compiler/parser.ts` に `JSDocTypeExpression` が、タグ `v1.5.3`（2015-07-15）にはなく、`v1.6.2`（2015-09-11）にはある。公式の説明は TypeScript 2.3 のリリース（ブログ 2017-04-27。リリースノートの見出し「Errors in .js files with `--checkJs`」に「JSDoc comments can be used to add some type information to your JavaScript code」）。wiki「JSDoc support in JavaScript」の最古のスナップショットは 2017-05-16 | **2015-09**（コード）／2017-04（公式文書） | 【確認】。`v1.6.2` より前の master に入った正確な日は未確認 | https://github.com/microsoft/TypeScript/blob/v1.6.2/src/compiler/parser.ts 、https://devblogs.microsoft.com/typescript/announcing-typescript-2-3/ 、https://www.typescriptlang.org/docs/handbook/release-notes/typescript-2-3.html |

### 1.2 資料の食い違いと未確認の点

- JSDoc の初出年: 英語版 Wikipedia の JSDoc 記事は、本文では「2001 年に Michael Mathews が JSDoc.pm を始めた」と書き、infobox では初版を 1999 年としている（Rhino の 1999-05-06 の例を出典にしている）。1999 年説は一次資料で確認できなかった。今回は SourceForge の登録日（2001-07）を採った。
- JSDoc の名前の初出（2001-07）の時点では、`{型}` の型式記法は確認できない。2003 年のスナップショットの「JSDoc Comment Standards」は `@argument radius ...` の形だけを説明している【確認】。規則 1 は「JSDoc という名前の記法の最初の登場」を採ると定めているので、それに従って 2001-07 を採用した。
- JSDoc 3（2010-03）を採ると Closure（2009-11）より後になり、順序が入れ替わる。前者（2001-07）を採るという規則に従ったので、順序は JSDoc → Closure のままである。参考までに、`{型}` 記法の初出（遅くとも 2005-07）を採っても順序は変わらない。
- JSDuck と TypeScript は、どの根拠の年月を採っても順序が変わらない（JSDuck は 2010-10〜2011-07、TypeScript は 2015-09〜2017-04）。

### 1.3 採用した順序

**JSDoc（2001-07） → Closure Compiler（2009-11） → JSDuck（2010-10） → TypeScript（2015-09）**

JSDuck と TypeScript は、表のうち最も早い公開根拠の年月を書いた。2 番目以降の根拠を採っても順序は同じである。

## 2. 粒度の判断基準（規則 5）

1 段階は、次の 1 つを追加する依頼とした。

1. **1 段階 = 文法規則 1 つ、または字句規則 1 つの追加。** ドキュメントが 1 つの記法として示している演算子・括弧・接頭辞・リテラルの種類 1 つが、1 段階になる（例: 前置 `?`、`.<…>`、`module:`、数値リテラル）。
2. **同じ記号でも、新しい生成規則が要る位置に現れるなら別段階にする。** 例: 名前の後ろの `?` は、レコードキー（`prop?: T`）とアロー関数型の引数名（`index?: T`）とで別段階にした。どちらも「型式」ではなく「名前」に付く記号で、それぞれ別の生成規則に入るからである。
3. **型式がすでに書ける位置で既存の演算子を使うだけなら、新しい段階にしない。** 例: Closure の `function(string, ...number)` の `...` と `function(?string=, number=)` の `=` は、関数の引数が型式なので、JSDoc の段階で入れた前置 `...` と後置 `=` の組み合わせとして扱った。
4. **要素の個数の違いは同じ段階に含める。** 例: 型引数 1 個と複数個（`Object.<string, number>`）、レコードのエントリ 1 個と複数個、キーだけのエントリ（`{…, c}`）、引数のない `function()`。
5. **既存の要素の組み合わせだけの例は段階にしない。** 例: `Person#Idea#consider`、`module:foo/bar.event:MyEvent`、`external:"jQuery.fn".starfairy`、`typeof import("./accounts").userAccount`、`String[]/Number[]...`。こうした例は、該当する段階の追加テスト入力として使える。
6. **同じ意味の別記法は別段階にする**（規則 3）。例: `Array.<T>` と `Array<T>`、`|` と `/`、前置 `?` と後置 `?`。
7. **型式でないものは段階にしない。** 例: `@param {number} [foo]` の角括弧（パラメータ名の記法）、キャスト `/** @type {T} */ (x)`、`@template [T=object]`、`@import {Pet} from "./types"`。
8. **名前の字句は JavaScript の識別子とし、キーワード風の名前（`null`、`undefined`、`const`、`Function` など）は「名前」の段階に含める。** 例外として、括弧のない小文字の `function` だけは、Closure の関数型の開始記号と衝突するので別段階にした（段階 37）。
9. **空白は段階にしない。** 段階 1 からトークン間の空白を許すものとして扱う（6 章の 6.4 を参照）。
10. **1 つの例が複数の要素を同時に導入する場合は、行や見出しが主題にしている要素を先にし、残りは例の中で左から現れる順に並べる**（例: `{(number|boolean)}` は見出しが「type union」なので、`|` を先、`( )` を後にした）。

## 3. 各流派で範囲としたドキュメント（規則 2）

| 流派 | ページ（読んだ順＝並べた順） | 範囲の注記 |
|---|---|---|
| JSDoc | ① https://jsdoc.app/tags-type → ② https://jsdoc.app/about-namepaths → ③ https://jsdoc.app/tags-module → ④ https://jsdoc.app/tags-external （⑤ https://jsdoc.app/tags-event も確認した） | ページ間の順序は依頼に列挙された順にした。tags-type の「You can use any Google Closure Compiler type expression」による Closure への委譲は取り込んでいない。委譲先は Closure 流派の段階として扱う（6.1）。③④⑤には、②にない新しい構文要素はなかった【確認】 |
| Closure | ① wiki「Types in the Closure Type System」 → ② developers.google.com の js-for-compiler | ①の「The JavaScript Type Language」表の行順で並べ、①にない要素を②から補う方針にした。②にだけある要素はなかった【確認】 |
| JSDuck | wiki「Type-Definitions」 | 「The basic syntax」の箇条書き順。「Google Closure Compiler Type Expressions」節の例 `{function((number\|string), RegExp=): boolean}` は既存要素の組み合わせだった |
| TypeScript | handbook「JSDoc Reference」（jsdoc-supported-types.html） | 先頭から順に読んだ。「Unsupported patterns」節の例も、出現した構文要素として数えた（新しい要素はなかった） |

## 4. 段階の表

列の意味は次のとおり。

- **出現位置**: そのドキュメントで初めて現れる見出し、表の行、または文の引用。
- **例となる入力**: ドキュメントの例を優先した。ドキュメントの例が他の段階の要素を含むか、波括弧の外側（`@param` など）を含む場合は、型式の部分だけを取り出した。ドキュメントに単独の例がないものは `stages-draft.md` か `admissible-set-trial.md` 付録 B のテスト入力（jsdoctypeparser `e72343c`）から取り、「（draft）」と付けた。
- **オラクル**: どのオラクル（JSDoc 3 の catharsis、Closure Compiler の JSDoc パーサ、JSDuck の型パーサ、TypeScript の JSDoc 型パーサ）が受理するかは、すべて未確認。「要確認」に加え、受理するオラクルが無いかもしれない理由が資料にあるものには「**除外候補**」と付け、理由を書いた。

### 4.1 JSDoc（段階 1〜19）

| # | 構文要素 | 出現位置（ページ: 見出し・引用） | 例となる入力 | オラクル |
|---|---|---|---|---|
| 1 | 型名（識別子） | tags-type: 表「Symbol name (name expression)」 | `boolean` | 要確認 |
| 2 | 名前パスの `.`（静的メンバ） | tags-type: 同じ行の `{myNamespace.MyClass}`。about-namepaths の「Basic Syntax Examples」にも `MyConstructor.staticMember` | `myNamespace.MyClass` | 要確認 |
| 3 | 和型の `\|` | tags-type: 表「Multiple types (type union)」「separated by \|」 | `number\|boolean`（draft） | 要確認 |
| 4 | グループ化の括弧 `( … )` | tags-type: 同じ行「with the entire list of types enclosed in parentheses」 | `(number\|boolean)` | 要確認 |
| 5 | 型適用 `.< … >`（型引数 1 個以上） | tags-type: 表「Arrays and objects (type applications and record types)」の `{Array.<MyClass>}`、`{Object.<string, number>}` | `Array.<MyClass>`、`Object.<string, number>` | 要確認 |
| 6 | 配列の後置 `[]` | tags-type: 同じ行の `{MyClass[]}`、「You can also indicate an array by appending [] to the type」 | `MyClass[]`、`string[]` | 要確認 |
| 7 | レコード型 `{ key: T, … }`（キーだけのエントリを含む） | tags-type: 同じ行の `{{a: number, b: string, c}}`、「Closure Compiler's syntax for documenting record types」 | `{a: number, b: string, c}` | 要確認 |
| 8 | ALL 型 `*` | tags-type: 同じ行の例 `{*} myObj.c`（`*` を説明する行はない） | `*` | 要確認 |
| 9 | 前置 `?`（nullable） | tags-type: 表「Nullable type」 | `?number` | 要確認 |
| 10 | 前置 `!`（non-nullable） | tags-type: 表「Non-nullable type」 | `!number` | 要確認 |
| 11 | 前置 `...`（可変長） | tags-type: 表「Variable number of that type」 | `...number` | 要確認 |
| 12 | 後置 `=`（省略可能） | tags-type: 表「Optional parameter」の `@param {number=} foo` | `number=` | 要確認 |
| 13 | 名前パスの `#`（インスタンスメンバ） | about-namepaths:「Basic Syntax Examples of Namepaths in JSDoc」の `MyConstructor#instanceMember` | `MyConstructor#instanceMember`、`Person#say` | 要確認 |
| 14 | 名前パスの `~`（内部メンバ） | about-namepaths: 同じ例の `MyConstructor~innerMember // note that JSDoc 2 uses a dash` | `MyConstructor~innerMember`、`Person~say` | 要確認 |
| 15 | `module:` 接頭辞（`/` を含むモジュールパス） | about-namepaths:「Special cases: modules, externals and events」の「@module names are prefixed by "module:"」と例の「Its name is module:foo/bar.」 | `module:foo/bar` | 要確認 |
| 16 | `external:` 接頭辞 | about-namepaths: 同じ節の「@external names are prefixed by "external:"」と「Its name is external:String.」 | `external:String` | 要確認 |
| 17 | `event:` 接頭辞（メンバ名に付く） | about-namepaths: 同じ節の「@event names are prefixed by "event:"」と `@event module:foo/bar.event:MyEvent` | `module:foo/bar.event:MyEvent`、`owner.event:Member`（draft） | 要確認。**除外候補**: 例は `@event` タグの名前であって型式ではない。catharsis が型式の中でこれを受理するかは資料からは分からない |
| 18 | 引用符付きのメンバ名 `."…"` | about-namepaths:「Namepaths of objects with special characters in the name」の `{@link chat."#channel"}`、「To refer to these you just need quote the names」 | `chat."#channel"`、`chat."#channel".open` | 要確認。**除外候補**: 例は `{@link}` の名前パスで、型式としての例はない |
| 19 | 引用符付きメンバ名の中のバックスラッシュエスケープ | about-namepaths: 同じ節の「Internal quotes in names should be escaped with backslashes」と `chat."#channel"."say-\"hello\""` | `chat."#channel"."say-\"hello\""` | 要確認。**除外候補**: 18 と同じ理由 |

### 4.2 Closure Compiler（段階 20〜30）

| # | 構文要素 | 出現位置（wiki の表の行・引用） | 例となる入力 | オラクル |
|---|---|---|---|---|
| 20 | 型適用 `< … >`（ドットなし。段階 5 の別記法） | wiki: 行「Type Application」の `?Array<string>`、`!Object<string, number>`。同じ行で `.<` を「Deprecated syntax」としている | `Array<string>`、`Object<string, number>` | 要確認 |
| 21 | 和型の区切り `,`（括弧内。段階 3 の別記法） | wiki: 行「Type Union」の「Deprecated syntax: `(number,boolean)`」 | `(number,boolean)` | 要確認。**除外候補**: wiki 自身が非推奨としている。参照実装は受理しないと試作で読んでいる（`admissible-set-trial.md`、コード読解による推定） |
| 22 | 和型の区切り `\|\|`（段階 3 の別記法） | wiki: 同じ行の「Deprecated syntax: `(number\|\|boolean)`」 | `(number\|\|boolean)` | 要確認。**除外候補**: 21 と同じ理由 |
| 23 | 後置 `?`（nullable。段階 9 の別記法） | wiki: 行「Nullable type」の「Deprecated syntax: `number?`」 | `number?` | 要確認 |
| 24 | 後置 `!`（non-nullable。段階 10 の別記法） | wiki: 行「Non-nullable type」の「Deprecated syntax: `Object!`」 | `Object!` | 要確認 |
| 25 | 関数型 `function( … )`（引数 0 個以上） | wiki: 行「Function Type」 | `function(string, boolean)`、`function()` | 要確認 |
| 26 | 関数型の戻り値 `: T` | wiki: 行「Function Return Type」 | `function(): number` | 要確認 |
| 27 | 関数型の `this:` | wiki: 行「Function `this` Type」 | `function(this:goog.ui.Menu, string)` | 要確認 |
| 28 | 関数型の `new:` | wiki: 行「Function `new` Type」 | `function(new:goog.ui.Menu, string)` | 要確認 |
| 29 | `typeof` 演算子 | wiki: 行「Typeof operator」 | `typeof ns` | 要確認 |
| 30 | ANY（UNKNOWN）型 `?`（単独） | wiki: 行「The ANY type」。dev では「The UNKNOWN type」`{?}` | `?` | 要確認 |

wiki の行「Primitive Type」「Instance Type」「Enum Type」は段階 1・2 の範囲、行「Record Type」は段階 7、行「Variable arguments」と「Function optional arguments」は段階 11・12 と段階 25 の組み合わせ（2 章の基準 3）、行「The ALL type」は段階 8 に当たる。

### 4.3 JSDuck（段階 31〜34）

| # | 構文要素 | 出現位置（Type-Definitions「The basic syntax」の箇条書き） | 例となる入力 | オラクル |
|---|---|---|---|---|
| 31 | 文字列リテラル型 `"…"`（二重引用符） | 「`{"blah"}` - a string value "blah".」 | `"blah"` | 要確認 |
| 32 | 数値リテラル型 | 「`{42}` - a number value 42.」 | `42` | 要確認 |
| 33 | 和型の区切り `/`（段階 3 の別記法） | 「`{Ext.Element/Object}` - a single Ext.Element or plain object」、「Multiple types can be separated by either a slash (`/`) or a pipe (`\|`)」 | `Ext.Element/Object`、`Boolean/"top"/"bottom"` | 要確認 |
| 34 | 後置 `...`（可変長。段階 11 の別記法） | 「`{String...}` - variable number of string arguments.」 | `String...`、`String[]/Number[]...` | 要確認 |

`{String[]}` と `{String[][]}` は段階 6 に当たる。`{Ext.Element}` は段階 1・2 に当たる。

### 4.4 TypeScript（段階 35〜43）

| # | 構文要素 | 出現位置（JSDoc Reference の見出し・引用） | 例となる入力 | オラクル |
|---|---|---|---|---|
| 35 | インデックスシグネチャ `{ [x: T]: U }` | `@type` 節:「The preceding two types are equivalent to the TypeScript types `{ [x: string]: number }` and `{ [x: number]: any }`. The compiler understands both syntaxes.」（コードブロックではなく本文中のコード） | `{ [x: string]: number }` | 要確認（参照実装は受理しないと試作で読んでいる） |
| 36 | アロー関数型 `( name: T, … ) => U` | `@type` 節:「You can specify function types using either TypeScript or Google Closure syntax」の `{(s: string, b: boolean) => number} TypeScript syntax` | `(s: string, b: boolean) => number`、`() => string`（draft） | 要確認 |
| 37 | 括弧のない小文字の `function`（型名として） | `@type` 節:「Or you can just use the unspecified `Function` type」の `/** @type {function} */`。「Legacy type synonyms」にも `function -> Function` | `function` | 要確認。**除外候補**: Closure 系の文法では `function` の後に `(` が必須なので、受理するのは TypeScript だけの可能性がある【推測】 |
| 38 | インポート型 `import("…")` | 見出し「Import types」の `{import("./types").Pet}` | `import("./types")`、`import("./types").Pet` | 要確認 |
| 39 | レコードの省略可能キー `key?: T` | `@typedef` 節:「any of these types can be declared using TypeScript syntax in a single-line `@typedef`」の `{{ prop1: string, prop2: string, prop3?: number }}`。「Unsupported patterns」にも `{{ a: string, b?: number }}` | `{ prop1: string, prop2: string, prop3?: number }` | 要確認 |
| 40 | アロー関数型の省略可能引数 `name?: T` | `@typedef` 節: 同じコードブロックの `{(data: string, index?: number) => boolean}` | `(data: string, index?: number) => boolean` | 要確認（参照実装は受理しないと試作で読んでいる） |
| 41 | レコード内のメソッドシグネチャ `name( … ): T` | 見出し「`@template`」の `@template {{ serious(): string }} Seriousalizable` | `{ serious(): string }` | 要確認（参照実装は受理しないと試作で読んでいる） |
| 42 | レコード内のコンストラクトシグネチャ `new( … ): T` | 見出し「Other supported patterns」:「A parameter can be a class constructor, using Google Closure syntax.」の `{{new(...args: any[]): object}}` | `{new(...args: any[]): object}` | 要確認（参照実装は受理しないと試作で読んでいる） |
| 43 | 名前付き引数の残余 `...name: T` | 同じ例の `...args: any[]` | `{new(...args: any[]): object}`、`(...x: T[]) => U`（draft 段階 26 の文法要素） | 要確認 |

TypeScript のページのうち次のものは、既存の段階に当たるか、型式ではない。

- `{string \| boolean}` と `{string \| null}` は段階 3（空白込み）。
- `{number[]}`、`{Array.<number>}`、`{Array<number>}` は段階 6、5、20。`{PromiseLike<string>}` は段階 20。
- `{{ a: string, b: number }}` は段階 7。`{Object.<string, number>}` は段階 5。
- `{function(string, boolean): number}` は段階 25・26。`{Function}` は段階 1。
- `{*}` と `{?}` は段階 8 と 30。
- `{typeof import("./accounts").userAccount}` は段階 29 と 38 の組み合わせ。
- `{const}`（キャストの例）は段階 1（名前）として扱った（6.5 を参照）。
- `{"hello world" | "Hello, world"}`（`@satisfies`）は段階 31 と 3 の組み合わせ。
- `{string=}`、`{...string}`、`{?number}`、`{!number}` は段階 12、11、9、10。
- `{{ a: string, b: number= }}`（Unsupported patterns）は段階 7 と 12 の組み合わせ。
- 型式ではないもの: `@param {string} [p3]`、`[p4="test"]`、`@import {Pet} from "./types"`、`@template [T=object]`、キャスト `/** @type {number} */ (numberOrString)`。

## 5. 集計

| 流派 | 段階数 | 段階番号 | うち除外候補 |
|---|---|---|---|
| JSDoc | 19 | 1〜19 | 3（17, 18, 19） |
| Closure Compiler | 11 | 20〜30 | 2（21, 22） |
| JSDuck | 4 | 31〜34 | 0 |
| TypeScript | 9 | 35〜43 | 1（37） |
| **計** | **43** | | **6** |

- 除外候補をすべて除くと 37 段階になる。ただし除外の判定はオラクルを動かしてから行う（規則 4）。
- 旧案（`stages-draft.md`）にあり、今回の範囲のドキュメントに無いため段階にしなかった構文要素（参考）: タプル `[A, B]`、`keyof`、前置 `=`（`=string`）、オペランドのない `...`、型名の `-`（`my-type`）、数値リテラルの字句の拡張（`0b`／`0o`／`0x`、符号、小数、指数）、単一引用符の文字列、文字列リテラルのエスケープ、引用符付きレコードキー、`module:"…"`（引用符付きモジュールパス）、末尾カンマ、レコードの区切りの `;` と改行、2009 年版 Closure 文書の `...[T]`。いずれも、`admissible-set-trial.md` の付録 B で全流派「X」（文書外）とされたもの、またはドキュメントを読み直しても見つからなかったものである【確認】。`external:"jQuery.fn"` は tags-external に例があるが、段階 16 と 18 の組み合わせとして扱った（6.2 を参照）。

## 6. 判断に迷った箇所とその理由

### 6.1 JSDoc の tags-type による Closure への委譲

tags-type は「You can use any Google Closure Compiler type expression」と書き、Closure の文書にリンクしている【確認】。
試作（`admissible-set-trial.md`）は委譲先を JSDoc の文書に取り込んでいた。
今回は取り込まなかった。
規則 2 が JSDoc の範囲を jsdoc.app のページとして列挙しており、規則 3 によって、委譲先にある要素は Closure の段階で 1 回だけ追加されるからである。
その結果、関数型、`Array<T>`、後置 `?`／`!`、`typeof`、単独の `?` は JSDoc ではなく Closure の段階になった。
取り込むと、これらは段階 12 と 13 の間に移り、Closure の段階は 0 になる。

### 6.2 JSDoc のページ間の順序と、`external:"…"` の扱い

規則 2 は「流派の中ではドキュメントに出現する順」と定めるが、JSDoc は複数ページにまたがる。
依頼に列挙された順（tags-type → about-namepaths → tags-module → tags-external）をページ間の順序とした。
この順序が段階に影響するのは、tags-external の `external:"jQuery.fn".starfairy` だけである。
about-namepaths が先なら、引用符付きの名前（段階 18）は先に入っているので、`external:"…"` は段階 16 と 18 の組み合わせになる。
ただし参照実装では、`external:` の直後の引用符付き名前は独立した変更（draft 段階 35、`519e996`）で入っている【確認：draft の記述】。
文法上は「接頭辞の直後に引用符付き名前を置く」という新しい生成規則が要るとも読めるので、段階 16 の追加テスト入力にするか、独立した段階にするかは決めきれなかった。

### 6.3 型式としての例がない名前パスの記法（段階 17〜19）

`event:`、引用符付きメンバ名とそのエスケープは、`@event` タグの名前や `{@link}` の中の名前パスとして例示されている。
`{…}` の型式の中に置いた例は、JSDoc のどのページにもない【確認】。
about-namepaths の範囲に含めるという規則 2 に従って段階にしたが、JSDoc 3 の型パーサ（catharsis）が型式の中でこれらを受理するかどうかは分からない。
そのため除外候補とした。
なお、JSDoc 3 が catharsis に依存していることは、`jsdoc/jsdoc` の 3.6.11 の `package.json`（`"catharsis": "^0.9.0"`）と現在の `packages/jsdoc-tag/package.json`（`"catharsis": "^0.11.0"`）で確かめた【確認】。

### 6.4 空白

tags-type の例 `{{a: number, b: string, c}}` と `{Object.<string, number>}`、TypeScript の `{string | boolean}` は、トークン間に空白を含む。
空白を段階にすると、どの流派のどこに置くかの根拠がドキュメントに無い。
そこで段階 1 から空白を許す前提にした（2 章の基準 9）。
空白の扱いを独立した段階にしたい場合は、最初に空白入りの例が出る段階 5（`Object.<string, number>`）に含めるのが規則 2 に最も近い【推測】。

### 6.5 名前とキーワード

- `{const}`（TypeScript のキャスト `/** @type {const} */(1)`）は、構文上は名前と区別できないので段階 1 に含めた。意味（const アサーション）はパーサの範囲外とした。
- 括弧のない小文字の `function`（段階 37）は、Closure の関数型（段階 25）と字句が衝突するので別段階にした。名前として扱うなら段階 1 に吸収され、段階は 42 になる。
- `null`、`undefined`、`Function` は名前として段階 1 に含めた。

### 6.6 1 つの例が 2 つの要素を同時に導入する場合

- `{(number|boolean)}`: 見出しが「type union」なので `|`（段階 3）を先、括弧（段階 4）を後にした。その結果、段階 3 の例はドキュメントにない `number|boolean`（draft の初期コミットのテスト入力 8）になった。逆の順にすると段階 3 の例が `(number)` になり、これもドキュメントにない。Closure wiki が「The parentheses may be omitted at the top-level expression」と書いていることも、括弧なしの `|` を先にする根拠になる。一方、tags-type と dev は括弧を必須のように書いている（「The parentheses are required」）。文書どうしが食い違っている【確認】。
- `{Array.<MyClass>}` と `{MyClass[]}`: 同じ行の例で、`.<>` が先に現れるので段階 5、6 の順にした。
- `*`（段階 8）は、tags-type に説明の行がなく、レコードの例の中に `{*} myObj.c` として現れるだけである。初出の位置に従ってレコード（段階 7）の後に置いた。
- `{new(...args: any[]): object}`: コンストラクトシグネチャ（段階 42）を先、残余引数（段階 43）を後にした。残余引数はこの例でしか現れない。

### 6.7 同じ記号を別の位置で使う場合

- `...` と `=` を関数の引数の中で使うこと（Closure の「Variable arguments」「Function optional arguments」）は、関数の引数がもともと型式なので、新しい段階にしなかった（基準 3）。ただし参照実装は、可変長を最後の引数に限る制約（draft 段階 16）を設けており、これは別の仕様になりうる。ドキュメントには、この制約を述べた文がない【確認：wiki と dev の該当行】。
- 名前の後ろの `?` は、レコードキー（段階 39）とアロー関数型の引数（段階 40）とで別段階にした（基準 2）。両者を「名前に付く `?`」として 1 段階にまとめる案もあり、その場合は 42 段階になる。
- 単独の `?`（段階 30）と前置 `?`（段階 9）は字句が同じだが、意味と生成規則が違うので別段階にした。Closure wiki の行の順序に従い、段階 30 は Closure の最後に置いた。

### 6.8 本文中のコードとコードブロック

TypeScript のインデックスシグネチャ（段階 35）は、コードブロックではなく本文中のコードとして現れる。
「出現する順」には本文中のコードも含まれると解釈して段階にした。
コードブロックだけを数えると決めるなら、この段階は外れる。

### 6.9 非推奨の記法

Closure wiki の「Deprecated syntax」（段階 21〜24）も、現在の公式ドキュメントに出現しているので段階にした。
`.<` も wiki では非推奨だが、JSDoc（段階 5）で先に入っている。
非推奨の記法を外すという規則は無いので外していない。
ただし `(number,boolean)` と `(number||boolean)` は、どのオラクルも受理しない可能性があるので除外候補とした（オラクルでの確認が必要）。

### 6.10 登場年月の根拠の種類がそろっていないこと

流派によって、得られた根拠の種類が違う。
JSDoc は SourceForge の登録、Closure は公式ブログとドキュメント、JSDuck はリポジトリ、TypeScript はタグ付きのソースコードと公式リリースノートである。
「型式の記法を初めて公開した」日を同じ基準でそろえることはできなかった。
ただし 1.2 節に書いたとおり、どの根拠を採っても（JSDoc 3 を採る場合を除き）順序は変わらない。

## 付録: 一次資料の取得メモ

- jsdoc.app の各ページ（tags-type、about-namepaths、tags-module、tags-external、tags-event）は、2026-11-21 に HTML を取得して本文を読んだ。
- Closure wiki は https://raw.githubusercontent.com/wiki/google/closure-compiler/Types-in-the-Closure-Type-System.md 、JSDuck wiki は https://raw.githubusercontent.com/wiki/senchalabs/jsduck/Type-Definitions.md を読んだ。
- dev ページ（https://developers.google.com/closure/compiler/docs/js-for-compiler ）は WebFetch の要約で表の行順を確かめた。原文の逐語確認はしていない。ただし dev にだけある構文要素がないことは、要約の行一覧（Type Name から The UNKNOWN type までの 16 行）と wiki の表との比較で確かめた。
- TypeScript は https://raw.githubusercontent.com/microsoft/TypeScript-Website/v2/packages/documentation/copy/en/javascript/JSDoc%20Reference.md を読んだ。公開サイトの HTML と同じ内容かどうかは確かめていない【推測：同じ】。
