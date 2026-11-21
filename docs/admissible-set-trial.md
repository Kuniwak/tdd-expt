# 許容集合オラクルの試作と、文書がどこまで木構造を決めるかの調査

## 要約

各流派の公式ドキュメントだけから JSDoc 型式の木構造がどこまで決まるかを、演算子ペアの単位と、参照実装（jsdoctypeparser e72343c）のテスト入力の単位の二通りで数えた。

- 演算子ペア（後述の 7×7 グループ表）では、両演算子が文書に存在するセルのうち明示的に決まる（D）割合は JSDoc 37%、Closure 40%、JSDuck 37%、TypeScript 0% だった。
  名前パス（`.`）がらみの自明なセルを除くと、D は 10〜13%（TypeScript は 0%）まで下がる。
  例から「普通はこう読む」と推せるもの（D\*）まで含めると、名前パス除外で 25〜44% になる。
- ただし決まらないセル（U）の許容集合は、どれも 2〜3 個の木の候補からなる有限集合であり、「何でも正解」にはならない。
- テスト入力 157 件（成功期待 141、失敗期待 16）では、文書の構文だけで導出できる入力のうち 90〜93% は木が一意に決まった（結合性だけの曖昧さと D\* を許せば 98〜100%）。
- 一方、文書の構文で導出できない入力（文書に記載のない構文や字句を含む）が成功期待入力の 59〜72% を占めた。
  懸念される「any」は、優先順位の曖昧さではなく、主にこの文書外の領域から生じる。
- 全 157 件に対して「文書だけで木が一意に決まる」入力の割合は JSDoc 34%、Closure 32%、JSDuck 32%、TypeScript 23% である（空白を無視できるという仮定込み。空白の仮定なしでは 17〜25%）。

## 方法と前提

### 流派ごとに「文書」とみなした範囲

各流派のページは、他流派の文書を明示的に取り込んでいる。
取り込みを無視すると JSDoc の関数型すら「記載なし」になり実態と乖離するため、ページ本文が明示的に委譲している先までを、その流派の文書とみなした。

- **JSDoc**：<https://jsdoc.app/tags-type> と、そこから委譲される Closure wiki の型ページ。
  tags-type には「You can use any Google Closure Compiler type expression」とあり、リンク先の Annotating-JavaScript-for-the-Closure-Compiler の型式節は「This content is moved to …/Types-in-the-Closure-Type-System」となっている。
- **Closure**：<https://github.com/google/closure-compiler/wiki/Types-in-the-Closure-Type-System>（以下「wiki」）と <https://developers.google.com/closure/compiler/docs/js-for-compiler>（以下「dev」）の両方。
- **JSDuck**：<https://github.com/senchalabs/jsduck/wiki/Type-Definitions> と、そこから委譲される dev。
  JSDuck のページは「JSDuck supports a basic syntax … and the syntax supported by Google Closure Compiler」とし、dev の `#types` にリンクしている。
- **TypeScript**：<https://www.typescriptlang.org/docs/handbook/jsdoc-supported-types.html> のみ。
  このページは「You can use most JSDoc type syntax and any TypeScript syntax」と述べるが、委譲先が特定の文書ではない（TypeScript 言語全体）ため取り込まなかった。
  この選択は TypeScript の結果を大きく左右する（「結論」の節で扱う）。

JSDoc の名前パス（`~` `#` `external:` `module:` `event:`）は jsdoc.app の別ページ（namepaths、tags-external、tags-module）に書かれている。
今回渡す計画の URL には含まれないため、「記載なし」とした。

### 判定区分

演算子ペアの判定には、依頼の D / U / N/A に加えて、中間の D\* を設けた。
D と U の境界で判断が割れるケースが多く、どちらかに押し込むと数字が判定者の好みで動いてしまうためである。

- **D**：明示的な規則、または意味の説明つきの例から、木が一意に決まる。
- **D\***：説明のない例、類推（`!` についての記述を `?` に及ぼすなど）、意味上の妥当性（Java のジェネリクスと同様、など）を使えば一つに絞れるが、文書の文面は他の木を排除していない。
- **U**：両方の演算子が文書にあるが、組み合わせたときの木が決まらない。
- **N/A**：少なくとも一方がその流派の文書にない。

割合は、厳密値 D/(D+D\*+U) と寛容値 (D+D\*)/(D+D\*+U) の二つを示す。

### 参照実装の挙動の確認方法

指示に従いコードは実行していない。
参照実装の挙動は、テストの期待値に書かれているものはそれを使い、書かれていないものは `peg_src/jsdoctype.pegjs` を PEG の順序付き選択として読んで推定した。
後者は本文中で「（コード読解による推定）」と明記した。

## 構文要素の有無表

優先順位表（wiki の Home.md）の行と列に現れる要素を対象にした。
Home.md は `.<` `<` を Open と Suffix（`.<>` `<>`）の両方に載せているが、同じ構文なので一つにまとめ、28 要素とした。

記号の意味は次のとおり。

- **○**：その流派自身のページに記載あり。
- **委**：委譲先の Closure 文書にのみ記載あり。
- **△**：限定的な形でのみ記載あり（備考参照）。
- **—**：記載なし。

| 区分 | 要素 | JSDoc | Closure | JSDuck | TS | 根拠と備考 |
|---|---|---|---|---|---|---|
| Operand | `?`（未知型） | 委 | ○ | 委 | ○ | wiki「The ANY type `?`」、dev「The UNKNOWN Type `{?}`」、TS「`@type {?}` - unknown type」 |
| Operand | 文字列リテラル | — | — | ○ | ○ | JSDuck「`{"blah"}` - a string value "blah"」、TS `@typedef {"hello world" \| "Hello, world"}` |
| Operand | `*` | ○ | ○ | 委 | ○ | JSDoc `{*} myObj.c`、wiki/dev「The ALL type `*`」、TS `@type {*}` |
| Operand | 名前 | ○ | ○ | ○ | ○ | 全流派 |
| Operand | 数値リテラル | — | — | ○ | — | JSDuck「`{42}` - a number value 42」。数値の字句形式（符号、小数、指数、16 進）は記載なし |
| Operand | ファイルパス | — | — | — | — | `module:` は jsdoc.app の別ページ。TS の `import("./types")` は文字列であり別構文 |
| Operand | メンバー名 | ○ | ○ | ○ | △ | JSDoc `myNamespace.MyClass`、Closure `goog.ui.Menu`、JSDuck `Ext.Element`。TS は `import("./types").Pet` のみ |
| Infix | `.` | ○ | ○ | ○ | △ | 同上 |
| Infix | `~` | — | — | — | — | jsdoc.app の namepaths ページにのみある |
| Infix | `#` | — | — | — | — | 同上 |
| Infix | `\|` | ○ | ○ | ○ | ○ | JSDoc `{(number\|boolean)}`、JSDuck「separated by either a slash (/) or a pipe (\|)」、TS `{string \| boolean}` |
| Infix | `/` | — | — | ○ | — | JSDuck のみ |
| 括弧 | `.<` … `>` | ○ | ○ | — | ○ | JSDoc `Array.<MyClass>`、wiki「Deprecated syntax: adding a dot before the `<`」、TS `Array.<number>`。dev には無い |
| 括弧 | `<` … `>` | 委 | ○ | 委 | ○ | wiki/dev `Array<string>`、TS `Array<number>` |
| 括弧 | `{ key: … }` | ○ | ○ | 委 | ○ | JSDoc `{{a: number, b: string, c}}`、TS `{{ a: string, b: number }}` |
| 括弧 | `(` … `)`（グループ化） | ○ | ○ | ○ | — | JSDoc/Closure の和型、JSDuck `function((number\|string), RegExp=)`。TS は関数引数、キャスト、`import()` の括弧のみで型のグループ化は無い |
| Prefix | `=` | — | — | — | — | どこにも無い |
| Prefix | `!` | ○ | ○ | 委 | ○ | JSDoc `{!number}`、TS `{!number}` |
| Prefix | `?` | ○ | ○ | 委 | ○ | JSDoc `{?number}`、TS `{?number}` |
| Prefix | `...` | ○ | ○ | 委 | ○ | JSDoc `@param {...number} num`、dev `function(string, ...number)`、TS `@param {...string} p1` |
| Prefix | `external:` | — | — | — | — | jsdoc.app の別ページ |
| Prefix | `module:` | — | — | — | — | jsdoc.app の別ページ |
| Prefix | `function(…):` | 委 | ○ | ○ | ○ | wiki/dev、JSDuck の例、TS `function(string, boolean): number` |
| Suffix | `=` | ○ | ○ | ○ | ○ | JSDoc `{number=} foo`、JSDuck `RegExp=`、TS `{string=} p2` |
| Suffix | `!` | 委 | ○ | — | — | wiki「Deprecated syntax: `Object!`」。dev には無い |
| Suffix | `?` | 委 | ○ | — | — | wiki「Deprecated syntax: `number?`」、`@type {Object?}`。dev には無い |
| Suffix | `...` | — | — | ○ | — | JSDuck「`{String...}` - variable number of string arguments」 |
| Suffix | `[]` | ○ | — | ○ | ○ | JSDoc「appending [] to the type」、JSDuck `String[][]`、TS `number[]`。Closure 文書には無い |

存在する要素数（28 中）は JSDoc 18、Closure 17、JSDuck 19、TypeScript 16 である。
`~` `#` ファイルパス `external:` `module:` 前置 `=` の 6 要素は、どの流派の文書にも無い。
これらは参照実装が JSDoc の別ページや独自判断で受理しているものである。

表外の構文として、`typeof`（wiki と TS）、アロー関数型 `=>` と `import("…")`（TS）、`function(this:T)` `function(new:T)`（Closure）がある。
Home.md に載っていないため、優先順位の集計からは外した。

## 優先順位の決定表

### セルをどう絞り、どうグループ化したか

Home.md の行と列を総当たりすると 34×36 のセルになるが、大半は木の形に影響しない。
木が割れうるのは、左側の演算子が右側に被演算子をとり（中置または前置）、右側の演算子が左側に被演算子をとる（中置または後置）組み合わせに限られる。
たとえば前置どうし（`?!a`）や後置どうし（`a?=`）は、受理されるなら木は一つしかない。
括弧類は区切りなので、存在する流派では常に一意である。
被演算子の行と列は隣接可否の情報であり、優先順位の関係ではない。

そこで左側を 7 グループ、右側を 7 グループにまとめた。
グループ化の基準は、参照実装の文法で同じ非終端記号から生成され、どの流派の文書でも同じ節で並べて説明されていることである。

- 左側：**NP**（`.`、`~` `#` を含むが後二者はどの流派にも無い）、**UNI**（`|` `/`）、**PN**（前置 `?` `!`）、**PO**（前置 `=`）、**PV**（前置 `...`）、**FN**（`function(…):` の戻り値位置）、**EXT**（`external:` `module:`）。
- 右側：**NP**、**UNI**、**SN**（後置 `?` `!`）、**SO**（後置 `=`）、**SV**（後置 `...`）、**ARR**（`[]`）、**GEN**（`<…>` `.<…>` による型適用）。

PN の中で `!` だけが D になるセルがある（後述）。
その場合はグループ全体を D\* とした。

### 判定の根拠として繰り返し使ったもの

いくつかの根拠は複数セルにまたがる。
個々のセルで繰り返さないよう、先にまとめる。

- **名前は原子的**：Closure は `{goog.ui.Menu}` を「Type Name … Specifies the name of a type」と説明し、JSDoc は `myNamespace.MyClass` を「namepath to a symbol」と呼び、JSDuck は `{Ext.Element}` を「a single Ext.Element」と説明する。
  したがって `.` の右側は識別子であり、`a.(b|c)` や `(?a).b` のような木は文書と矛盾する。
  NP が絡むセル（NP×NP を除く）はこの根拠で D とした。
  TypeScript は `.` の例が `import("./types").Pet` しかないため D\* にとどめた。
- **関数型の和**：wiki は `{function(string): string|function(number): number}` を「unions of function types」の例として挙げる。
  これにより `function():A|B` は `(function():A)|B` に決まる。
  ただし同じ wiki の和型の行は「the parentheses should be included in sub-expressions to avoid ambiguity: `function(): (number|boolean)` vs `function(): number|boolean`」とも書いており、曖昧だと認めている。
  例のほうが木を確定させるので D とした（迷いあり）。
- **`!` と和**：wiki は `{!Object|undefined}` を「may hold an Object, or remain undefined」と説明する。
  これで `!A|B` は `(!A)|B` に決まるが、`?` についての例は無い。
  そこで PN×UNI は D\* とした。
- **nullable 型の型適用**：wiki は `?Array<string>` を「A nullable array of strings」、`!Set<!YourType>` を「A non-null Set …」と説明する。
  PN×GEN は wiki を持つ JSDoc と Closure で D である。
  dev には説明のない `{!Foo<string>}` しかないため、JSDuck は D\* とした。
- **型適用の主語は名前**：GEN の例はすべて名前への適用であり、dev は「Similar to Java generics」と書く。
  これを使えば `(a|b)<c>` や `(function():A)<B>` を排除できるが、文書に明文の規則は無い。
  UNI×GEN、PV×GEN、FN×GEN（と TS の PN×GEN）は D\* とした。
- **nullable と optional**：wiki は `?Object=` を「Optional (may be undefined), may be null」と説明し、関数の省略可能引数の行で「Nullability of arguments is determined by the unadorned type annotation」と書く。
  「`=` を外した注釈の nullability」と読めば `(?A)=` に決まるが、`?(A=)` でも意味は同じ集合になり、wiki 自身が「being nullable and being optional are orthogonal properties」とも書く。
  PN×SO は D\* とした。
  dev は `function(?string=, number=)` を「one optional, nullable string」と説明するだけなので、JSDuck も D\*。
- **JSDuck の組み合わせ例**：JSDuck は `{String[]/Number[]...}` を「variable number of string or number arrays」と説明する。
  これで `[]` は `/` より強く、後置 `...` は `/` より弱いことが決まる（UNI×ARR と UNI×SV が D）。
  `{Ext.Element/Object}`「a single Ext.Element or plain object」も NP×UNI を明示的に支える。

### 流派ごとの表

各セルは「左演算子が先にあり、右演算子が後に来る」入力（例：行 PN、列 ARR なら `?a[]`）の判定である。
PO 行と EXT 行は全流派で N/A なので省いた（各流派 14 セル）。

#### JSDoc（tags-type と wiki）

| 左＼右 | NP | UNI | SN | SO | SV | ARR | GEN |
|---|---|---|---|---|---|---|---|
| NP | U（結合性） | D | D | D | N/A | D | D |
| UNI | D | U（結合性） | U | U | N/A | U | D\* |
| PN | D | D\* | U | D\* | N/A | U | D |
| PV | D | U | U | U | N/A | U | D\* |
| FN | D | D | U | U | N/A | U | D\* |

#### Closure（wiki と dev）

| 左＼右 | NP | UNI | SN | SO | SV | ARR | GEN |
|---|---|---|---|---|---|---|---|
| NP | U（結合性） | D | D | D | N/A | N/A | D |
| UNI | D | U（結合性） | U | U | N/A | N/A | D\* |
| PN | D | D\* | U | D\* | N/A | N/A | D |
| PV | D | U | U | U | N/A | N/A | D\* |
| FN | D | D | U | U | N/A | N/A | D\* |

#### JSDuck（JSDuck ページと dev）

| 左＼右 | NP | UNI | SN | SO | SV | ARR | GEN |
|---|---|---|---|---|---|---|---|
| NP | U（結合性） | D | N/A | D | D | D | D |
| UNI | D | U（結合性） | N/A | U | D | D | D\* |
| PN | D | U | N/A | D\* | U | U | D\* |
| PV | D | U | N/A | U | U | U | D\* |
| FN | D | U | N/A | U | U | U | D\* |

dev には `!A|B` の例が無く、wiki の関数型の和の例も無いため、PN×UNI と FN×UNI は JSDoc や Closure と違って U になる。

#### TypeScript（JSDoc サポートのページのみ）

| 左＼右 | NP | UNI | SN | SO | SV | ARR | GEN |
|---|---|---|---|---|---|---|---|
| NP | U（結合性） | D\* | N/A | D\* | N/A | D\* | D\* |
| UNI | D\* | U（結合性） | N/A | U | N/A | U | D\* |
| PN | D\* | U | N/A | U | N/A | U | D\* |
| PV | D\* | U | N/A | U | N/A | U | D\* |
| FN | D\* | U | N/A | U | N/A | U | D\* |

ページは各構文を単独の例でしか示さず、組み合わせの例は `string | null` と `function(string, boolean): number` 程度しかない。
このため D は一つも無い。

### 件数

| 流派 | D | D\* | U | N/A | 厳密 D/(D+D\*+U) | 寛容 (D+D\*)/(…) | NP 除外の厳密 | NP 除外の寛容 |
|---|---|---|---|---|---|---|---|---|
| JSDoc | 11 | 5 | 14 | 19 | 37% | 53% | 2/20 = 10% | 35% |
| Closure | 10 | 5 | 10 | 24 | 40% | 60% | 2/16 = 13% | 44% |
| JSDuck | 11 | 5 | 14 | 19 | 37% | 53% | 2/20 = 10% | 35% |
| TypeScript | 0 | 12 | 13 | 24 | 0% | 48% | 0/16 = 0% | 25% |

NP 除外の列は、NP の行と列を取り除いた残り（UNI、PN、PV、FN × UNI、SN、SO、SV、ARR、GEN のうち存在するもの）で数えた。
NP のセルは「名前は原子的」という一つの根拠でまとめて決まっており、演算子の優先順位を本当に決めているわけではない。
優先順位の決まり具合を見るなら、こちらの列のほうが実態に近い。

U の中には結合性だけのセル（NP×NP と UNI×UNI）が含まれる。
採点時に和と名前パスの連鎖を平坦化（n 項化）して比較するなら、これらは U から外れる。
その場合、NP 除外の厳密値は JSDoc 2/19、Closure 2/15、JSDuck 2/19、TypeScript 0/15 となり、ほぼ変わらない。

## テスト入力で見た割合

### 判定区分

e72343c の `tests/test_parsing.js` から `typeExprStr` に代入されている入力 157 件を抜き出した（成功期待 141、失敗期待 16）。
各入力を流派ごとに次の区分に分けた。

- **A**：文書の構文の組み合わせで導出でき、木が一意。
- **W**：A と同じだが、空白を無視してよいという仮定が要る（空白の位置が文書の例に無い）。
- **S**：D\* の判定を使えば一意。
- **Ma**：曖昧さが結合性（`a.b.c`、`A|B|C`）だけ。
- **M**：複数の木の候補がある。
- **Q**：文書の部品の組み合わせで導出でき、木も一意だが、受理すべきかどうかが文書で決まらない（失敗期待入力のみ）。
- **X**：文書に無い構文や字句を含み、文書の構文から導出できない。

組み合わせの扱いは次のように定めた。
列の要素数（引数、レコードのエントリ、型引数、和の項）の 1 個と n 個の違いは組み合わせとして許し、0 個（`{}`、`function()`、`() => string`）は例がある場合だけ許した。
戻り値型の省略のような「部品が欠ける」形も、例がある場合だけ許した。
名前の字句は JavaScript の識別子と仮定した（`$` `_` は A、`my-type` は X）。

### 集計

| 流派 | A | W | S | Ma | M | Q | X | 全 157 件中 A | 全 157 件中 A+W | 成功期待 141 件中 A+W | 文書内（X 以外の成功期待）で A+W | 文書内で A+W+S+Ma |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| JSDoc | 40 | 13 | 1 | 3 | 1 | 5 | 94 | 25% | 34% | 38% | 53/58 = 91% | 57/58 = 98% |
| Closure | 38 | 12 | 1 | 3 | 1 | 5 | 97 | 24% | 32% | 35% | 50/55 = 91% | 54/55 = 98% |
| JSDuck | 40 | 10 | 1 | 3 | 0 | 5 | 98 | 25% | 32% | 35% | 50/54 = 93% | 54/54 = 100% |
| TypeScript | 27 | 9 | 0 | 3 | 1 | 2 | 115 | 17% | 23% | 26% | 36/40 = 90% | 39/40 = 98% |

失敗期待 16 件は、どの流派でも X（11〜14 件）か Q（2〜5 件）に分かれ、文書が「不正である」と明言する入力は一件も無かった。
文書を閉世界（記載の無い構文は不正）として読めば X の失敗期待入力は「拒否」と決まり、参照実装と一致する。
開世界（記載の無い構文については何も言っていない）として読めば、受理も拒否も許容される。

X の内訳を見ると、多い順に `module:` と `external:`（20 件）、引用符つきメンバー名と `~` `#` `event:`（18 件）、数値リテラルの字句形式（13〜14 件）、タプル（6 件と `[...][]` の 3 件）、引用符つきレコードキー、単一引用符の文字列、文字列のエスケープ（13〜18 件）である。
いずれも参照実装が JSDoc の別ページや TypeScript の言語仕様から取り込んだ構文で、今回の文書には書かれていない。

入力ごとの判定は付録に載せた。

### この集計から読めること

テストの大半は構文要素を一つずつ確かめる入力であり、演算子が競合する入力は `Foo|function():Returned?`、`?string=`、`superOwner.owner.Member=`、`LeftType|MiddleType|RightType` などわずかしかない。
文書内の入力で一意率が 90% を超えるのは、文書が優先順位を決めているからではない。
テストがそもそも優先順位を試していないからである。
したがってこの割合を、前節の演算子ペアの割合の反証として読むわけにはいかない。

## 参照実装と文書の食い違い

### D と D\* の判定に対する食い違い

前節で D または D\* とした各セルについて、参照実装の木を確かめた。
食い違いは見つからなかった。

確かめた対応は次のとおりである。
テストに期待値があるものは「テスト」、無いものは「（コード読解による推定）」と記す。

- NP×SO：`superOwner.owner.Member=` は `Optional(Member(Member(superOwner, owner), Member))`（テスト）。
- PN×SO：`?string=` は `Optional(Nullable(string))`（テスト）。
- FN×UNI：`function(string): string|function(number): number` は `Union(Function, Function)`（コード読解による推定。`FunctionTypeExprReturnableOperand` が和を含まない）。
- PN×UNI：`!Object|undefined` は `Union(NotNullable(Object), undefined)`（コード読解による推定）。
- PN×GEN：`?Array<string>` は `Nullable(Generic(Array, [string]))`（コード読解による推定）。
- UNI×SV と UNI×ARR：`String[]/Number[]...` は `Variadic(Union(Array(String), Array(Number)))`（コード読解による推定）。
- NP×UNI、UNI×GEN、PV×GEN、FN×GEN：いずれも D/D\* の木と一致（コード読解による推定）。

### 文書に記載のある構文を参照実装が拒否するもの

優先順位ではなく受理範囲の食い違いとして、次のものがある（いずれもコード読解による推定）。

- wiki が「Deprecated syntax」として挙げる和型 `(number,boolean)` と `(number||boolean)`（Closure と、wiki を取り込む JSDoc）。
- TS ページの `{ [x: string]: number }`（「The compiler understands both syntaxes」とある）、`{{new(...args: any[]): object}}`、`@template` の制約 `{{ serious(): string }}`、`(data: string, index?: number) => boolean`、`typeof import("./accounts").userAccount`。

### 文書の部品から導出できるのに参照実装が拒否するもの

文書の部品の組み合わせで導出でき、木も一意だが、参照実装は拒否するものがある。
文書が組み合わせを禁止していないので、食い違いとまでは言えず、受理範囲が文書で決まらない例として記録する。

- テストで拒否が期待されているもの：`?!string`、`!?string`、`function(...VariadicParam, UnexpectedLastParam)`、`function(new:NewObject, this:ThisObject)` とその逆順。
- テストには無いが、PEG の順序付き選択の性質から拒否されると読めるもの（コード読解による推定）：`string[]=`、`?string[]`、`!Object[]`、`string?[]`。
  たとえば `?string[]` では、最上位の選択肢で `UnaryUnionTypeExpr` が `ArrayTypeExpr` より先にあり、`?string` で成功した時点で選択が確定する。
  その後に入力末尾を期待して `[` で失敗するため、構文エラーになる。
  `string[]=` は JSDoc の `{MyClass[]}` と `{number=}` の組み合わせであり、`@param {string[]=}` は実務で珍しくないと思われる。
  fixtures にもこの形は含まれていなかった。

### 文書どうしの食い違い

dev は和型について「Note the parentheses, which are required」と書き、JSDoc の tags-type も「the entire list of types enclosed in parentheses」と書く。
一方で wiki は「The parentheses may be omitted at the top-level expression」と書き、dev 自身も別の箇所で `{string|number|null}` を使っている。
参照実装は括弧なしの和を受理しており、wiki の側に立っている。

### 補足：wiki の優先順位表と参照実装の食い違い

依頼の範囲外だが、作業中に気づいたので記録する（コード読解による推定）。
Home.md の表は、前置 `?` 行と後置 `=` 列を `<`（`?(a=)`）としているが、テストは `?string=` を `(?string)=` と期待している。
同じ表は `?a[]` を `(?a)[]`、`function():a[]` を `(function():a)[]`、`a[]=` を `(a[])=` としているが、e72343c の文法ではそれぞれ構文エラー、`function():(a[])`、構文エラーになると読める。
Home.md は e72343c とは別の版か、設計意図を書いたものである可能性がある。

## 許容集合の試作例

U のセルから代表例を選び、文書と矛盾しない木の候補をすべて挙げた。
木は `Union(左, 右)` のように、ノード種別と子の並びだけで書く。
「参照」は e72343c の木である。

1. **`?string[]`**（PN×ARR、JSDoc/JSDuck/TS で U）
   許容集合：{ `Array(Nullable(string))`, `Nullable(Array(string))` }。
   参照：構文エラー（コード読解による推定）。
   参照実装が許容集合のどちらも出さないため、この入力は参照との差分テストでは採点できない。
2. **`A|B[]`**（UNI×ARR、JSDoc/TS で U、JSDuck では D）
   許容集合：{ `Union(A, Array(B))`, `Array(Union(A, B))` }。
   参照：`Union(A, Array(B))`。
   JSDuck では `String[]/Number[]...` の例により前者に決まる。
3. **`function():A|B`**（FN×UNI、JSDuck/TS で U、JSDoc/Closure では D）
   許容集合：{ `Union(Function(→A), B)`, `Function(→Union(A, B))` }。
   参照：`Union(Function(→A), B)`。
4. **`?A|B`**（PN×UNI、JSDuck/TS で U、JSDoc/Closure では D\*）
   許容集合：{ `Union(Nullable(A), B)`, `Nullable(Union(A, B))` }。
   参照：`Union(Nullable(A), B)`。
5. **`...A|B`**（PV×UNI、全流派で U）
   許容集合：{ `Variadic(Union(A, B))`, `Union(Variadic(A), B)` }。
   参照：`Variadic(Union(A, B))`。
6. **`A|B=`**（UNI×SO、全流派で U）
   許容集合：{ `Union(A, Optional(B))`, `Optional(Union(A, B))` }。
   参照：`Union(A, Optional(B))`。
   Closure Library 由来の fixtures には `function(EVENTOBJ):?|{handleEvent:function(?):?}|null=` のような形があり、書き手は和全体を省略可能とする意図だった可能性がある（推測）。その場合、参照の木は書き手の意図と逆になる。
7. **`...*=`**（PV×SO、全流派で U。JSDoc の fixtures に実在する入力）
   許容集合：{ `Variadic(Optional(Any))`, `Optional(Variadic(Any))` }。
   参照：`Variadic(Optional(Any))`（コード読解による推定）。
8. **`function():A[]`**（FN×ARR、JSDoc/JSDuck/TS で U）
   許容集合：{ `Function(→Array(A))`, `Array(Function(→A))` }。
   参照：`Function(→Array(A))`（コード読解による推定。Home.md の表は後者を示す）。
9. **`Foo|function():Returned?`**（UNI×SN と FN×SN、JSDoc/Closure で U。テストの「operator precedence」節の唯一の入力）
   許容集合：{ `Union(Foo, Nullable(Function(→Returned)))`, `Union(Foo, Function(→Nullable(Returned)))`, `Nullable(Union(Foo, Function(→Returned)))` }。
   参照：`Union(Foo, Nullable(Function(→Returned)))`。
10. **`A|B|C`**（UNI×UNI、全流派で U）
    許容集合：{ `Union(A, Union(B, C))`, `Union(Union(A, B), C)` }。AST が n 項の和を許すなら `Union(A, B, C)` も加わる。
    参照：`Union(A, Union(B, C))`。
    意味は同じなので、採点側で平坦化すれば一つにまとまる。

どの例でも候補は 2〜3 個であり、木の形は列挙できた。
許容集合の判定は「候補集合への所属」として機械的に実装できる。

## 結論

### 「許容集合の大部分が any になる」という懸念について

優先順位に限れば、この懸念は当たっていない。
決まらないセルでも、候補は演算子の結合の仕方の違いで生じる 2〜3 個の木に限られ、許容集合は小さな有限集合になる。
ただし割合で見ると、演算子どうしの相対的な強さを文書が明示的に決めているのは、名前パスを除けば 10〜13%（TypeScript は 0%）にすぎない。
「ほとんど決めていない」という前半の見立ては正しく、「だから any になる」という後半が正しくない。

any に近い状況は、別の場所で生じている。
成功期待のテスト入力のうち 59〜72% は文書に無い構文や字句を含み、開世界の読み方をとるなら、そこでは受理も拒否も、どんな木も許容される。
これは許容集合の設計では解決できず、どの文書を渡すか（JSDoc の名前パスのページや TypeScript の言語仕様を含めるか）と、文書外の入力を採点対象から外すかの決定で扱うことになる。

### D の割合を下げている流派と演算子

流派で見ると、TypeScript のページがもっとも何も決めていない。
組み合わせの例がほぼ無く、D は 0 件である。
このページは「most JSDoc type syntax and any TypeScript syntax」と書いており、TypeScript 言語の文法（コンパイラの実装が事実上の仕様）を文書として認めるなら、`|` `[]` `<>` `=>` などの関係は大部分が決まるはずである（この点は今回確認していない）。

演算子で見ると、U が集中しているのは次の三つである。

- 前置 `...`：右側のどの演算子（`|`、`=`、`?`、`[]`）との関係もどの流派でも決まらない。
- 後置 `=` と後置 `?`：`A|B=`、`function():A=`、`function():A?` がどの流派でも決まらない。
- `[]`：`?a[]`、`function():a[]` がどの流派でも決まらず、`a|b[]` も JSDuck 以外では決まらない。

逆に、`!A|B`、`function():A|B`、`?Array<T>` は wiki の説明つきの例で決まっており、wiki を取り込む JSDoc と Closure では D である。
JSDuck の取り込み先は dev であって wiki ではないため、同じセルが U に落ちる。
文書の範囲をどこで切るかで、D の数は流派ごとに数件ずつ動く。

### 採点に使える一意な核の大きさ

テスト入力で数えると、文書だけで木が一意に決まる入力は全 157 件中 JSDoc 53 件、Closure 50 件、JSDuck 50 件、TypeScript 36 件である（空白の仮定込み。仮定なしでは 40、38、40、27 件）。
結合性を平坦化し D\* を認めれば、それぞれ 4 件前後増える。
文書内の入力に限れば一意率は 90% を超えるので、文書内の入力を許容集合で採点する方式そのものは成立しそうである。

ただし、この核のほとんどは単一の構文要素を確かめる入力で、優先順位をほとんど試していない。
優先順位の採点力を持たせるには、前節の U セルから入力を生成し、許容集合（2〜3 個の木）で採点する追加の入力群が要る。
その際は、参照実装が許容集合のどれも出さない入力（`?string[]`、`string[]=` など）を差分テストの対象から外すか、許容集合を参照実装と独立に持つ必要がある。

## 付録 A：判定に迷ったケース

- `function():A|B`：wiki は「to avoid ambiguity」と書いて曖昧さを認める一方、関数型の和の例で木を確定させている。後者を優先して D とした。
- `?A=`：「unadorned type annotation」の一文を `(?A)=` の根拠と読めるが、意味上はどちらの木でも同じ集合になる。D\* とした。
- `!A|B` から `?A|B` への類推：両者は文書上いつも並べて説明されるが、`?` についての例は無い。D\* とした。
- 型適用の主語：「Similar to Java generics」とすべての例が名前への適用であることから、`(a|b)<c>` は排除できそうだが明文は無い。D\* とした。
- TypeScript の `.`：`import("./types").Pet` の例しかなく、名前の連鎖 `a.b` は組み合わせとして許した。NP 関連は D\* とした。
- 数値と文字列の字句：JSDuck の `{42}` と `{"blah"}` だけでは、符号、小数、指数、16 進、単一引用符、エスケープの扱いが決まらない。JavaScript のリテラルに倣うのが自然だが、文書には書かれていないので X とした。
- 空のリスト：`{}`、`function()`（TS）、`() => string` は 0 個の例が無いため X とした。この扱いを緩めると、各流派で 1〜3 件ずつ A が増える。
- 空白：空白の位置は木の形に影響しないが、受理されるかは文書に書かれていない。W として別に数えた。
- 失敗期待の `?!string` など：文書の部品の組み合わせで導出できるため、文書からは受理（木は一意）とも読める。参照実装の拒否と食い違うとまでは言えないので Q とした。
- JSDoc の和型の括弧：tags-type は括弧を要求するように読めるが、取り込んだ wiki は最上位での省略を許す。取り込み先を優先した。

## 付録 B：入力ごとの判定

列は流派ごとの区分（A、W、S、Ma、M、Q、X）である。
「期待」は参照実装のテストが成功（ok）を期待するか、例外（fail）を期待するかを示す。
入力は JavaScript のソース上の文字列リテラルの中身をそのまま載せており、`\\` は実際の入力では一つのバックスラッシュである。

| # | 分類 | 入力 | 期待 | JSDoc | Closure | JSDuck | TS |
|---|---|---|---|---|---|---|---|
| 1 | 数値 | `0123456789` | ok | X | X | A | X |
| 2 | 数値 | `0.0` | ok | X | X | X | X |
| 3 | 数値 | `.0` | ok | X | X | X | X |
| 4 | 数値 | `.05` | ok | X | X | X | X |
| 5 | 数値 | `-0` | ok | X | X | X | X |
| 6 | 数値 | `+0` | ok | X | X | X | X |
| 7 | 数値 | `3e5` | ok | X | X | X | X |
| 8 | 数値 | `3e+5` | ok | X | X | X | X |
| 9 | 数値 | `3e-5` | ok | X | X | X | X |
| 10 | 数値 | `3.14e5` | ok | X | X | X | X |
| 11 | 数値 | `3.14e54` | ok | X | X | X | X |
| 12 | 数値 | `0b01` | ok | X | X | X | X |
| 13 | 数値 | `0o01234567` | ok | X | X | X | X |
| 14 | 数値 | `0x0123456789abcdef` | ok | X | X | X | X |
| 15 | 文字列 | `""` | ok | X | X | A | A |
| 16 | 文字列 | `''` | ok | X | X | X | X |
| 17 | 文字列 | `'\a'` | ok | X | X | X | X |
| 18 | 文字列 | `'\a\''` | ok | X | X | X | X |
| 19 | 文字列 | `"string"` | ok | X | X | A | A |
| 20 | 文字列 | `"マルチバイト"` | ok | X | X | A | A |
| 21 | 文字列 | `"\n\"\t"` | ok | X | X | X | X |
| 22 | 文字列 | `"\string with\ \"escapes\\"` | ok | X | X | X | X |
| 23 | 文字列 | `"string with "unescaped quote"` | fail | X | X | X | X |
| 24 | 文字列 | `"string with \\"unescaped quote"` | fail | X | X | X | X |
| 25 | その他 | (空文字列) | fail | X | X | X | X |
| 26 | その他 | `Invalid type` | fail | X | X | X | X |
| 27 | ワイルドカード | `*` | ok | A | A | A | A |
| 28 | ワイルドカード | `?` | ok | A | A | A | A |
| 29 | ジェネリック | `[][]` | ok | X | X | X | X |
| 30 | ジェネリック | `[TupleType][]` | ok | X | X | X | X |
| 31 | ジェネリック | `[TupleType1, TupleType2][]` | ok | X | X | X | X |
| 32 | ジェネリック | `Generic<ParamType>` | ok | A | A | A | A |
| 33 | ジェネリック | `Generic<Inner<ParamType>>` | ok | A | A | A | A |
| 34 | ジェネリック | `Generic<ParamType1,ParamType2>` | ok | A | A | A | A |
| 35 | ジェネリック | `Generic < ParamType1, ParamType2 >` | ok | W | W | W | W |
| 36 | ジェネリック | `Generic.<ParamType>` | ok | A | A | X | A |
| 37 | ジェネリック | `Generic.<ParamType1,ParamType2>` | ok | A | A | X | A |
| 38 | ジェネリック | `Generic .< ParamType1 , ParamType2 >` | ok | W | W | X | W |
| 39 | ジェネリック | `ParamType[]` | ok | A | X | A | A |
| 40 | ジェネリック | `ParamType[][]` | ok | A | X | A | A |
| 41 | ジェネリック | `ParamType [ ] [ ]` | ok | W | X | W | W |
| 42 | ジェネリック | `Promise*Error` | fail | X | X | X | X |
| 43 | レコード | `{}` | ok | X | X | X | X |
| 44 | レコード | `{key:ValueType}` | ok | A | A | A | A |
| 45 | レコード | `{keyOnly}` | ok | A | A | A | X |
| 46 | レコード | `{"keyOnly"}` | ok | X | X | X | X |
| 47 | レコード | `{'keyOnly'}` | ok | X | X | X | X |
| 48 | レコード | `{"ke\\y\Only\""}` | ok | X | X | X | X |
| 49 | レコード | `{"key"Only"}` | fail | X | X | X | X |
| 50 | レコード | `{"key\\"Only"}` | fail | X | X | X | X |
| 51 | レコード | `{key1:ValueType1,key2:ValueType2}` | ok | A | A | A | A |
| 52 | レコード | `{key1:ValueType1,key2:ValueType2\r\n}` | ok | X | X | X | X |
| 53 | レコード | `{key:ValueType1,keyOnly}` | ok | A | A | A | X |
| 54 | レコード | `{ key1 : ValueType1 , key2 : ValueType2 }` | ok | W | W | W | W |
| 55 | レコード | `{ key1 : ValueType1 , key2 : ValueType2  }` | ok | W | W | W | W |
| 56 | レコード | `{'quoted-key':ValueType}` | ok | X | X | X | X |
| 57 | レコード | `{'\quoted-key':ValueType}` | ok | X | X | X | X |
| 58 | レコード | `{'q\uoted-key':ValueType}` | ok | X | X | X | X |
| 59 | タプル | `[]` | ok | X | X | X | X |
| 60 | タプル | `[TupleType]` | ok | X | X | X | X |
| 61 | タプル | `[TupleType1, TupleType2]` | ok | X | X | X | X |
| 62 | タプル | `[TupleConcreteType, ...TupleVarargsType]` | ok | X | X | X | X |
| 63 | タプル | `[TupleConcreteType, TupleBrokenVarargsType...]` | ok | X | X | X | X |
| 64 | タプル | `[TupleAnyVarargs, ...]` | ok | X | X | X | X |
| 65 | 関数 | `function()` | ok | A | A | A | X |
| 66 | 関数 | `function(Param)` | ok | A | A | A | X |
| 67 | 関数 | `function(Param1,Param2)` | ok | A | A | A | X |
| 68 | 関数 | `function(...VariadicParam)` | ok | A | A | A | X |
| 69 | 関数 | `function(Param,...VariadicParam)` | ok | A | A | A | X |
| 70 | 関数 | `function(...VariadicParam, UnexpectedLastParam)` | fail | Q | Q | Q | X |
| 71 | 関数 | `function():Returned` | ok | A | A | A | X |
| 72 | 関数 | `function(this:ThisObject)` | ok | A | A | A | X |
| 73 | 関数 | `function(this:ThisObject, param1)` | ok | A | A | A | X |
| 74 | 関数 | `function(new:NewObject)` | ok | A | A | A | X |
| 75 | 関数 | `function(new:NewObject, param1)` | ok | A | A | A | X |
| 76 | 関数 | `function(new:NewObject, this:ThisObject)` | fail | Q | Q | Q | X |
| 77 | 関数 | `function(this:ThisObject, new:NewObject)` | fail | Q | Q | Q | X |
| 78 | 関数 | `function( Param1 , Param2 ) : Returned` | ok | W | W | W | X |
| 79 | 関数 | `() => string` | ok | X | X | X | X |
| 80 | 名前 | `TypeName` | ok | A | A | A | A |
| 81 | 名前 | `my-type` | ok | X | X | X | X |
| 82 | 名前 | `$` | ok | A | A | A | A |
| 83 | 名前 | `_` | ok | A | A | A | A |
| 84 | 名前パス | `owner.Member` | ok | A | A | A | A |
| 85 | 名前パス | `owner . Member` | ok | W | W | W | W |
| 86 | 名前パス | `owner."Mem.ber"` | ok | X | X | X | X |
| 87 | 名前パス | `owner.''` | ok | X | X | X | X |
| 88 | 名前パス | `owner.'\a'` | ok | X | X | X | X |
| 89 | 名前パス | `owner."Mem\ber"` | ok | X | X | X | X |
| 90 | 名前パス | `owner.'Mem\ber'` | ok | X | X | X | X |
| 91 | 名前パス | `owner."Mem.ber\""` | ok | X | X | X | X |
| 92 | 名前パス | `owner."Me\m\"ber\\"` | ok | X | X | X | X |
| 93 | 名前パス | `owner."Mem\\ber\""` | ok | X | X | X | X |
| 94 | 名前パス | `owner."Mem.ber\"` | fail | X | X | X | X |
| 95 | 名前パス | `superOwner.owner.Member` | ok | Ma | Ma | Ma | Ma |
| 96 | 名前パス | `superOwner.owner.Member=` | ok | Ma | Ma | Ma | Ma |
| 97 | 名前パス | `owner~innerMember` | ok | X | X | X | X |
| 98 | 名前パス | `owner ~ innerMember` | ok | X | X | X | X |
| 99 | 名前パス | `superOwner~owner~innerMember` | ok | X | X | X | X |
| 100 | 名前パス | `superOwner~owner~innerMember=` | ok | X | X | X | X |
| 101 | 名前パス | `owner#instanceMember` | ok | X | X | X | X |
| 102 | 名前パス | `owner # instanceMember` | ok | X | X | X | X |
| 103 | 名前パス | `superOwner#owner#instanceMember` | ok | X | X | X | X |
| 104 | 名前パス | `superOwner#owner#instanceMember=` | ok | X | X | X | X |
| 105 | 名前パス | `owner.event:Member` | ok | X | X | X | X |
| 106 | external | `external:string` | ok | X | X | X | X |
| 107 | external | `external : String#rot13` | ok | X | X | X | X |
| 108 | external | `external : String~rot13` | ok | X | X | X | X |
| 109 | external | `external:"jQuery.fn"` | ok | X | X | X | X |
| 110 | external | `external:"jQuery.fn".someMethod#abc` | ok | X | X | X | X |
| 111 | external | `external:"jQuery.fn".someMethod#event:abc` | ok | X | X | X | X |
| 112 | external | `external:"jQuery.fn"#event:abc` | ok | X | X | X | X |
| 113 | module | `module:path/to/file` | ok | X | X | X | X |
| 114 | module | `module : path/to/file` | ok | X | X | X | X |
| 115 | module | `(module:path/to/file).member` | ok | X | X | X | X |
| 116 | module | `module:path/to/file.member` | ok | X | X | X | X |
| 117 | module | `module:path/to/file.event:member` | ok | X | X | X | X |
| 118 | module | `module:path/to#file#event:member` | ok | X | X | X | X |
| 119 | module | `module:"path/to/file".event:member` | ok | X | X | X | X |
| 120 | module | `module:"path\\to\file\"".event:member` | ok | X | X | X | X |
| 121 | module | `module:'\path'.event:member` | ok | X | X | X | X |
| 122 | module | `module:'path\\to\file\''.event:member` | ok | X | X | X | X |
| 123 | module | `module:"path/t"o/file".event:member` | fail | X | X | X | X |
| 124 | module | `module:"path/t\\"o/file".event:member` | fail | X | X | X | X |
| 125 | module | `module:'path/to/file'.event:member` | ok | X | X | X | X |
| 126 | 修飾子 | `?=` | ok | A | A | A | A |
| 127 | 修飾子 | `string=` | ok | A | A | A | A |
| 128 | 修飾子 | `=string` | ok | X | X | X | X |
| 129 | 修飾子 | `?string` | ok | A | A | A | A |
| 130 | 修飾子 | `string?` | ok | A | A | X | X |
| 131 | 修飾子 | `string =` | ok | W | W | W | W |
| 132 | 修飾子 | `= string` | ok | X | X | X | X |
| 133 | 修飾子 | `? string` | ok | W | W | W | W |
| 134 | 修飾子 | `string ?` | ok | W | W | X | X |
| 135 | 修飾子 | `?string=` | ok | S | S | S | M |
| 136 | 修飾子 | `string?=` | ok | A | A | X | X |
| 137 | 修飾子 | `?!string` | fail | Q | Q | Q | Q |
| 138 | 修飾子 | `!?string` | fail | Q | Q | Q | Q |
| 139 | 修飾子 | `...PrefixVariadic` | ok | A | A | A | A |
| 140 | 修飾子 | `SuffixVariadic...` | ok | X | X | A | X |
| 141 | 修飾子 | `...` | ok | X | X | X | X |
| 142 | 修飾子 | `...!Object` | ok | A | A | A | A |
| 143 | 修飾子 | `...?` | ok | A | A | A | A |
| 144 | 修飾子 | `!Object` | ok | A | A | A | A |
| 145 | 修飾子 | `Object!` | ok | A | A | X | X |
| 146 | 修飾子 | `! Object` | ok | W | W | W | W |
| 147 | 修飾子 | `Object !` | ok | W | W | X | X |
| 148 | 組合せ | `LeftType\|RightType` | ok | A | A | A | A |
| 149 | 組合せ | `LeftType\|MiddleType\|RightType` | ok | Ma | Ma | Ma | Ma |
| 150 | 組合せ | `(LeftType\|RightType)` | ok | A | A | A | X |
| 151 | 組合せ | `( LeftType \| RightType )` | ok | W | W | W | X |
| 152 | 組合せ | `LeftType/RightType` | ok | X | X | A | X |
| 153 | 組合せ | `(unclosedParenthesis, ` | fail | X | X | X | X |
| 154 | 組合せ | `typeof foo` | ok | A | A | X | A |
| 155 | 組合せ | `keyof foo` | ok | X | X | X | X |
| 156 | 組合せ | `keyof typeof foo` | ok | X | X | X | X |
| 157 | 優先順位 | `Foo\|function():Returned?` | ok | M | M | X | X |
