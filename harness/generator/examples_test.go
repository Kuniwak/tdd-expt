package generator_test

import (
	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

func n(k generator.Kind, text string, children ...*generator.Node) *generator.Node {
	return &generator.Node{Kind: k, Text: text, Children: children}
}

func name(s string) *generator.Node { return n(generator.Name, s) }

// example is a documented example of a stage (stages-v2.md, renumbered)
// built as a tree.
type example struct {
	stage int
	tree  *generator.Node
	want  string
	use   []requirement.Element
}


var examples = []example{
	{1, name("boolean"), "boolean", els(1)},
	{2, n(generator.StaticMember, "", name("myNamespace"), name("MyClass")), "myNamespace.MyClass", els(1, 2)},
	{3, n(generator.Union, "", name("number"), name("boolean")), "number|boolean", els(1, 3)},
	{4, n(generator.Paren, "", n(generator.Union, "", name("number"), name("boolean"))), "(number|boolean)", els(1, 3, 4)},
	{5, n(generator.DotApply, "", name("Object"), name("string"), name("number")), "Object.<string,number>", els(1, 5)},
	{6, n(generator.ArrayPostfix, "", name("MyClass")), "MyClass[]", els(1, 6)},
	{7, n(generator.Record, "", n(generator.Field, "a", name("number")), n(generator.Field, "b", name("string")), n(generator.Field, "c")), "{a:number,b:string,c}", els(1, 7)},
	{8, n(generator.All, ""), "*", els(8)},
	{9, n(generator.PrefixNullable, "", name("number")), "?number", els(1, 9)},
	{10, n(generator.PrefixNonNull, "", name("number")), "!number", els(1, 10)},
	{11, n(generator.PrefixVariadic, "", name("number")), "...number", els(1, 11)},
	{12, n(generator.PostfixOptional, "", name("number")), "number=", els(1, 12)},
	{13, n(generator.InstanceMember, "", name("MyConstructor"), name("instanceMember")), "MyConstructor#instanceMember", els(1, 13)},
	{14, n(generator.InnerMember, "", name("MyConstructor"), name("innerMember")), "MyConstructor~innerMember", els(1, 14)},
	{15, n(generator.Module, "foo/bar"), "module:foo/bar", els(15)},
	{16, n(generator.External, "String"), "external:String", els(16)},
	{17, n(generator.StaticMember, "", name("owner"), n(generator.Event, "Member")), "owner.event:Member", els(1, 2, 17)},
	{18, n(generator.StaticMember, "", name("chat"), n(generator.Quoted, "#channel")), `chat."#channel"`, els(1, 2, 18)},
	{19, n(generator.StaticMember, "", n(generator.StaticMember, "", name("chat"), n(generator.Quoted, "#channel")), n(generator.Quoted, `say-\"hello\"`)), `chat."#channel"."say-\"hello\""`, els(1, 2, 18, 19)},
	{20, n(generator.Apply, "", name("Object"), name("string"), name("number")), "Object<string,number>", els(1, 20)},
	{21, n(generator.PostfixNullable, "", name("number")), "number?", els(1, 21)},
	{22, n(generator.PostfixNonNull, "", name("Object")), "Object!", els(1, 22)},
	{23, n(generator.Function, "", name("string"), name("boolean")), "function(string,boolean)", els(1, 23)},
	{24, n(generator.FunctionReturn, "", n(generator.Function, ""), name("number")), "function():number", els(1, 23, 24)},
	{25, n(generator.Function, "", n(generator.FunctionThis, "", name("Menu")), name("string")), "function(this:Menu,string)", els(1, 23, 25)},
	{26, n(generator.Function, "", n(generator.FunctionNew, "", name("Menu")), name("string")), "function(new:Menu,string)", els(1, 23, 26)},
	{27, n(generator.Typeof, "", name("ns")), "typeof ns", els(1, 27)},
	{28, n(generator.Unknown, ""), "?", els(28)},
	{29, n(generator.StringLiteral, "blah"), `"blah"`, els(29)},
	{30, n(generator.NumberLiteral, "42"), "42", els(30)},
	{31, n(generator.SlashUnion, "", n(generator.StaticMember, "", name("Ext"), name("Element")), name("Object")), "Ext.Element/Object", els(1, 2, 31)},
	{32, n(generator.PostfixVariadic, "", name("String")), "String...", els(1, 32)},
	{33, n(generator.Record, "", n(generator.IndexSignature, "x", name("string"), name("number"))), "{[x:string]:number}", els(1, 7, 33)},
	{34, n(generator.Arrow, "", n(generator.Param, "s", name("string")), n(generator.Param, "b", name("boolean")), name("number")), "(s:string,b:boolean)=>number", els(1, 34)},
	{35, n(generator.FunctionName, ""), "function", els(35)},
	{36, n(generator.StaticMember, "", n(generator.Import, "./types"), name("Pet")), `import("./types").Pet`, els(1, 2, 36)},
	{37, n(generator.Record, "", n(generator.Field, "prop1", name("string")), n(generator.OptionalField, "prop3", name("number"))), "{prop1:string,prop3?:number}", els(1, 7, 37)},
	{38, n(generator.Arrow, "", n(generator.Param, "data", name("string")), n(generator.OptionalParam, "index", name("number")), name("boolean")), "(data:string,index?:number)=>boolean", els(1, 34, 38)},
	{39, n(generator.Record, "", n(generator.MethodSignature, "serious", name("string"))), "{serious():string}", els(1, 7, 39)},
	{40, n(generator.Record, "", n(generator.ConstructSignature, "", n(generator.RestParam, "args", n(generator.ArrayPostfix, "", name("any"))), name("object"))), "{new(...args:any[]):object}", els(1, 6, 7, 40, 41)},
	{41, n(generator.Arrow, "", n(generator.RestParam, "x", n(generator.ArrayPostfix, "", name("T"))), name("U")), "(...x:T[])=>U", els(1, 6, 34, 41)},
}

func els(es ...requirement.Element) []requirement.Element { return es }
