# ハーネスの構築中に置いた仮定

ハーネスの構築中に、計画書とこれまでの決定だけでは決まらなかった判断を、2 つの原則（TDD の指示あり／なしの ITT の比較、現実の vibe coding への忠実さ）とこれまでの決定に照らして仮定した。
利用者と認識を合わせた後、採用したものは DR に移す。

## A1. 付録 C の分布の求め方

- **フィクスチャの範囲**：計画 1.5 の要件 5 は「closure-library、DefinitelyTyped、jsdoc、JSDuck、TypeScript」と書いたが、jsdoctypeparser（`5166cc4`）に JSDuck のフィクスチャはない。代わりに catharsis のフィクスチャがある。`catharsis-types`、`closure-library-types`、`definitely-typed-types`、`jsdoc-types`、`typescript-types` の 5 つを使い、構文エラーの例を集めた `erring-typescript-types` は使わない。
- **重み**：重複を除いた式の約 98% が DefinitelyTyped なので、そのまま混ぜると TypeScript の分布だけで決まる。5 つの出どころに同じ重みを与える。
- **大きさと深さの数え方**：jsdoctypeparser の構文木（permissive）の節の数と、根から葉までの最長の節の数とする。ただし、2 分木で入れ子になる和型（`a | b | c` が `UNION(UNION(a, b), c)` になる）は 1 つの n 項の節として数え、名前パス（`a.b.c`）の入れ子は深さに数えない。そのまま数えると、和型の要素の数で深さが増え、最大値が 831 になるためである。
- **抽出の仕方**：(深さ, 大きさ) の組を同時分布から抽出し、生成器はその深さ以下で、その大きさにできるだけ近い木を作る。段階によっては使える構文要素が限られ、抽出した大きさの木が作れない（例えば段階 1 は大きさ 1 の木しか作れない）ので、作れる範囲で最も近い大きさにする。
