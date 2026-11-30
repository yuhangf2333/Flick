package main

// The 专题 packs. Each line is a card: front|back, and optionally |hint
// (shown under the front, as the meaning of a verb to conjugate) and
// |note (shown under the answer).

var topics = []topic{
	{
		id: "en-food", title: "食物 50 词", lang: langEnglish, kind: "词汇",
		icon: "coffee", hue: hueAmber,
		blurb: "水果、蔬菜、肉和调料，点菜、逛超市、看菜谱最先用到的 50 个词。",
		lines: `apple|苹果
banana|香蕉
orange|橙子
grape|葡萄
strawberry|草莓
watermelon|西瓜
pineapple|菠萝
peach|桃子
pear|梨
lemon|柠檬
tomato|番茄
potato|土豆
carrot|胡萝卜
onion|洋葱
garlic|大蒜
cabbage|卷心菜
mushroom|蘑菇
cucumber|黄瓜
pepper|辣椒；胡椒
corn|玉米
rice|米饭；大米
noodles|面条
bread|面包
dumpling|饺子
egg|鸡蛋
beef|牛肉
pork|猪肉
chicken|鸡肉；鸡
lamb|羊肉
fish|鱼
shrimp|虾
tofu|豆腐
cheese|奶酪
butter|黄油
milk|牛奶
yogurt|酸奶
salt|盐
sugar|糖
vinegar|醋
soy sauce|酱油
soup|汤
salad|沙拉
sandwich|三明治
cake|蛋糕
cookie|饼干
ice cream|冰淇淋
chocolate|巧克力
coffee|咖啡
tea|茶
juice|果汁`,
	},
	{
		id: "en-irregular", title: "不规则动词 50 个", lang: langEnglish, kind: "动词变化",
		icon: "repeat", hue: hueBlue,
		blurb: "看原形，想出过去式和过去分词。最常用的 50 个，按变化规律排在一起，记一组带一组。",
		lines: `be|was / were · been|是
have|had · had|有
do|did · done|做
go|went · gone|去
come|came · come|来
get|got · got / gotten|得到
make|made · made|制作
take|took · taken|拿
give|gave · given|给
see|saw · seen|看见
know|knew · known|知道
think|thought · thought|想
say|said · said|说
tell|told · told|告诉
find|found · found|找到
leave|left · left|离开
feel|felt · felt|感觉
bring|brought · brought|带来
buy|bought · bought|买
catch|caught · caught|抓住
teach|taught · taught|教
fight|fought · fought|打架
keep|kept · kept|保持
sleep|slept · slept|睡觉
meet|met · met|遇见
pay|paid · paid|付钱
send|sent · sent|发送
spend|spent · spent|花费
build|built · built|建造
lose|lost · lost|失去
hold|held · held|握住
stand|stood · stood|站
understand|understood · understood|理解
sit|sat · sat|坐
run|ran · run|跑
begin|began · begun|开始
drink|drank · drunk|喝
swim|swam · swum|游泳
sing|sang · sung|唱歌
eat|ate · eaten|吃
fall|fell · fallen|落下
write|wrote · written|写
drive|drove · driven|开车
ride|rode · ridden|骑
speak|spoke · spoken|说（语言）
break|broke · broken|打破
choose|chose · chosen|选择
forget|forgot · forgotten|忘记
wear|wore · worn|穿；戴
throw|threw · thrown|扔`,
	},
	{
		id: "en-travel", title: "出行旅行 40 词", lang: langEnglish, kind: "词汇",
		icon: "rocket", hue: 200,
		blurb: "从订票、过安检到办入住，一趟旅行会遇到的 40 个词。",
		lines: `airport|机场
flight|航班
passport|护照
visa|签证
ticket|票
boarding pass|登机牌
luggage|行李
suitcase|行李箱
backpack|背包
gate|登机口
departure|出发
arrival|到达
delay|延误
customs|海关
security check|安检
hotel|酒店
reservation|预订
check in|办理入住；办理登机
check out|退房
reception|前台
single room|单人间
map|地图
guide|导游；指南
tourist|游客
souvenir|纪念品
currency|货币
exchange rate|汇率
subway|地铁
taxi|出租车
bus stop|公交车站
train station|火车站
platform|站台
one-way ticket|单程票
round trip|往返
timetable|时刻表
destination|目的地
itinerary|行程
sightseeing|观光
insurance|保险
emergency|紧急情况`,
	},
	{
		id: "pt-food", title: "葡语 · 食物 50 词", lang: langPortuguese, kind: "词汇",
		icon: "coffee", hue: hueRed,
		blurb: "巴西葡语的餐桌词汇，带上冠词一起记：o 是阳性，a 是阴性。",
		lines: `o pão|面包
o arroz|米饭
o feijão|豆子
a carne|肉；牛肉
o frango|鸡肉
o peixe|鱼
o ovo|鸡蛋
o queijo|奶酪
a manteiga|黄油
o leite|牛奶
o café|咖啡
o chá|茶
o suco|果汁
a água|水
a cerveja|啤酒
o vinho|葡萄酒
o açúcar|糖
o sal|盐
a pimenta|辣椒；胡椒
o azeite|橄榄油
o macarrão|意面
a batata|土豆
o tomate|番茄
a cebola|洋葱
o alho|大蒜
a cenoura|胡萝卜
a alface|生菜
o milho|玉米
a mandioca|木薯
a fruta|水果
a maçã|苹果
a banana|香蕉
a laranja|橙子
o limão|柠檬；青柠
o morango|草莓
a uva|葡萄
o abacaxi|菠萝
a melancia|西瓜
o mamão|木瓜
a manga|芒果
o bolo|蛋糕
o sorvete|冰淇淋
o chocolate|巧克力
o biscoito|饼干
a sopa|汤
a salada|沙拉
o sanduíche|三明治
o café da manhã|早餐
o almoço|午餐
o jantar|晚餐`,
	},
	{
		id: "pt-presente", title: "葡语 · 现在时变位", lang: langPortuguese, kind: "动词变位",
		icon: "repeat", hue: hueGreen,
		blurb: "20 个最常用动词的陈述式现在时（presente do indicativo）。按巴西的说法记 eu / você / nós / vocês 四个人称。",
		lines: `ser|eu sou;você, ele, ela é;nós somos;vocês, eles, elas são|是（本质）
estar|eu estou;você, ele, ela está;nós estamos;vocês, eles, elas estão|是（状态）；在
ter|eu tenho;você, ele, ela tem;nós temos;vocês, eles, elas têm|有
fazer|eu faço;você, ele, ela faz;nós fazemos;vocês, eles, elas fazem|做
ir|eu vou;você, ele, ela vai;nós vamos;vocês, eles, elas vão|去
poder|eu posso;você, ele, ela pode;nós podemos;vocês, eles, elas podem|能够
dizer|eu digo;você, ele, ela diz;nós dizemos;vocês, eles, elas dizem|说
dar|eu dou;você, ele, ela dá;nós damos;vocês, eles, elas dão|给
ver|eu vejo;você, ele, ela vê;nós vemos;vocês, eles, elas veem|看见
saber|eu sei;você, ele, ela sabe;nós sabemos;vocês, eles, elas sabem|知道
querer|eu quero;você, ele, ela quer;nós queremos;vocês, eles, elas querem|想要
vir|eu venho;você, ele, ela vem;nós vimos;vocês, eles, elas vêm|来
sair|eu saio;você, ele, ela sai;nós saímos;vocês, eles, elas saem|出去
pôr|eu ponho;você, ele, ela põe;nós pomos;vocês, eles, elas põem|放
ler|eu leio;você, ele, ela lê;nós lemos;vocês, eles, elas leem|读
trazer|eu trago;você, ele, ela traz;nós trazemos;vocês, eles, elas trazem|带来
pedir|eu peço;você, ele, ela pede;nós pedimos;vocês, eles, elas pedem|请求；点（菜）
falar|eu falo;você, ele, ela fala;nós falamos;vocês, eles, elas falam|说话|-ar 规则动词：-o, -a, -amos, -am
comer|eu como;você, ele, ela come;nós comemos;vocês, eles, elas comem|吃|-er 规则动词：-o, -e, -emos, -em
abrir|eu abro;você, ele, ela abre;nós abrimos;vocês, eles, elas abrem|打开|-ir 规则动词：-o, -e, -imos, -em`,
	},
	{
		id: "pt-preterito", title: "葡语 · 过去时变位", lang: langPortuguese, kind: "动词变位",
		icon: "calendar", hue: 280,
		blurb: "简单过去时（pretérito perfeito）：常用不规则动词，加上三类规则动词各一个作对照。",
		lines: `ser / ir|eu fui;você, ele, ela foi;nós fomos;vocês, eles, elas foram|是；去|两个动词的过去时完全一样，靠上下文区分
estar|eu estive;você, ele, ela esteve;nós estivemos;vocês, eles, elas estiveram|是（状态）；在
ter|eu tive;você, ele, ela teve;nós tivemos;vocês, eles, elas tiveram|有
fazer|eu fiz;você, ele, ela fez;nós fizemos;vocês, eles, elas fizeram|做
poder|eu pude;você, ele, ela pôde;nós pudemos;vocês, eles, elas puderam|能够
dizer|eu disse;você, ele, ela disse;nós dissemos;vocês, eles, elas disseram|说
dar|eu dei;você, ele, ela deu;nós demos;vocês, eles, elas deram|给
ver|eu vi;você, ele, ela viu;nós vimos;vocês, eles, elas viram|看见
saber|eu soube;você, ele, ela soube;nós soubemos;vocês, eles, elas souberam|知道
querer|eu quis;você, ele, ela quis;nós quisemos;vocês, eles, elas quiseram|想要
vir|eu vim;você, ele, ela veio;nós viemos;vocês, eles, elas vieram|来
pôr|eu pus;você, ele, ela pôs;nós pusemos;vocês, eles, elas puseram|放
trazer|eu trouxe;você, ele, ela trouxe;nós trouxemos;vocês, eles, elas trouxeram|带来
falar|eu falei;você, ele, ela falou;nós falamos;vocês, eles, elas falaram|说话|-ar 规则动词：-ei, -ou, -amos, -aram
comer|eu comi;você, ele, ela comeu;nós comemos;vocês, eles, elas comeram|吃|-er 规则动词：-i, -eu, -emos, -eram
abrir|eu abri;você, ele, ela abriu;nós abrimos;vocês, eles, elas abriram|打开|-ir 规则动词：-i, -iu, -imos, -iram`,
	},
}
