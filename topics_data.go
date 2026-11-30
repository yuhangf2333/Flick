package main

// The 专题 packs. Each line is a card: front|back, and optionally |hint
// (shown under the front, as the meaning and tense of a verb to
// conjugate) and |note (shown under the answer). A conjugation's back
// is its persons, separated by ";", each "person form".

var topics = []topic{
	{
		id: "pt-verbs", title: "常见动词变位",
		icon: "repeat", hue: hueGreen,
		lines: `ser|eu sou;você, ele, ela é;nós somos;vocês, eles, elas são|是（本质） · 现在时
estar|eu estou;você, ele, ela está;nós estamos;vocês, eles, elas estão|是（状态）；在 · 现在时
ter|eu tenho;você, ele, ela tem;nós temos;vocês, eles, elas têm|有 · 现在时
fazer|eu faço;você, ele, ela faz;nós fazemos;vocês, eles, elas fazem|做 · 现在时
ir|eu vou;você, ele, ela vai;nós vamos;vocês, eles, elas vão|去 · 现在时
poder|eu posso;você, ele, ela pode;nós podemos;vocês, eles, elas podem|能够 · 现在时
dizer|eu digo;você, ele, ela diz;nós dizemos;vocês, eles, elas dizem|说 · 现在时
dar|eu dou;você, ele, ela dá;nós damos;vocês, eles, elas dão|给 · 现在时
ver|eu vejo;você, ele, ela vê;nós vemos;vocês, eles, elas veem|看见 · 现在时
saber|eu sei;você, ele, ela sabe;nós sabemos;vocês, eles, elas sabem|知道 · 现在时
querer|eu quero;você, ele, ela quer;nós queremos;vocês, eles, elas querem|想要 · 现在时
vir|eu venho;você, ele, ela vem;nós vimos;vocês, eles, elas vêm|来 · 现在时
sair|eu saio;você, ele, ela sai;nós saímos;vocês, eles, elas saem|出去 · 现在时
pôr|eu ponho;você, ele, ela põe;nós pomos;vocês, eles, elas põem|放 · 现在时
ler|eu leio;você, ele, ela lê;nós lemos;vocês, eles, elas leem|读 · 现在时
trazer|eu trago;você, ele, ela traz;nós trazemos;vocês, eles, elas trazem|带来 · 现在时
pedir|eu peço;você, ele, ela pede;nós pedimos;vocês, eles, elas pedem|请求；点（菜） · 现在时
falar|eu falo;você, ele, ela fala;nós falamos;vocês, eles, elas falam|说话 · 现在时|-ar 规则动词：-o, -a, -amos, -am
comer|eu como;você, ele, ela come;nós comemos;vocês, eles, elas comem|吃 · 现在时|-er 规则动词：-o, -e, -emos, -em
abrir|eu abro;você, ele, ela abre;nós abrimos;vocês, eles, elas abrem|打开 · 现在时|-ir 规则动词：-o, -e, -imos, -em
ser / ir|eu fui;você, ele, ela foi;nós fomos;vocês, eles, elas foram|是；去 · 过去时|两个动词的过去时完全一样，靠上下文区分
estar|eu estive;você, ele, ela esteve;nós estivemos;vocês, eles, elas estiveram|是（状态）；在 · 过去时
ter|eu tive;você, ele, ela teve;nós tivemos;vocês, eles, elas tiveram|有 · 过去时
fazer|eu fiz;você, ele, ela fez;nós fizemos;vocês, eles, elas fizeram|做 · 过去时
poder|eu pude;você, ele, ela pôde;nós pudemos;vocês, eles, elas puderam|能够 · 过去时
dizer|eu disse;você, ele, ela disse;nós dissemos;vocês, eles, elas disseram|说 · 过去时
dar|eu dei;você, ele, ela deu;nós demos;vocês, eles, elas deram|给 · 过去时
ver|eu vi;você, ele, ela viu;nós vimos;vocês, eles, elas viram|看见 · 过去时
saber|eu soube;você, ele, ela soube;nós soubemos;vocês, eles, elas souberam|知道 · 过去时
querer|eu quis;você, ele, ela quis;nós quisemos;vocês, eles, elas quiseram|想要 · 过去时
vir|eu vim;você, ele, ela veio;nós viemos;vocês, eles, elas vieram|来 · 过去时
pôr|eu pus;você, ele, ela pôs;nós pusemos;vocês, eles, elas puseram|放 · 过去时
trazer|eu trouxe;você, ele, ela trouxe;nós trouxemos;vocês, eles, elas trouxeram|带来 · 过去时
falar|eu falei;você, ele, ela falou;nós falamos;vocês, eles, elas falaram|说话 · 过去时|-ar 规则动词：-ei, -ou, -amos, -aram
comer|eu comi;você, ele, ela comeu;nós comemos;vocês, eles, elas comeram|吃 · 过去时|-er 规则动词：-i, -eu, -emos, -eram
abrir|eu abri;você, ele, ela abriu;nós abrimos;vocês, eles, elas abriram|打开 · 过去时|-ir 规则动词：-i, -iu, -imos, -iram`,
	},
}
