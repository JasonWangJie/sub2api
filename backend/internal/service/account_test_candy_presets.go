package service

// These are the two existing manual candy presets, including their Markdown tables.
var scheduledCandyPrompts = map[string]string{
	"zh": `不使用任何外部工具回答以下问题。一个黑色袋子里有苹果味、桃子味和西瓜味的糖果，每种口味都有圆形和五角星形。每次可以凭手感选择一种形状，取出的糖果不放回。数量如下表。

| 形状 | 苹果味 | 桃子味 | 西瓜味 |
| --- | --- | --- | --- |
| 圆形 | 7 | 9 | 8 |
| 五角星形 | 7 | 6 | 4 |

最少取出多少颗糖果，才能保证同时拥有不同形状的苹果味和桃子味糖果？
圆形苹果味配五角星形桃子味，或圆形桃子味配五角星形苹果味，均满足要求。`,
	"en": `Answer the following without using external tools. A black bag holds apple, peach, and watermelon candies, each in round and five-pointed star shapes. You may choose the shape by touch before each draw. Drawn candies are not returned to the bag. The table shows how many there are.

| Shape | Apple | Peach | Watermelon |
| --- | --- | --- | --- |
| Round | 7 | 9 | 8 |
| Star | 7 | 6 | 4 |

What is the smallest number of draws that guarantees an apple candy and a peach candy with different shapes?
Either a round apple candy and a star-shaped peach candy or a round peach candy and a star-shaped apple candy counts.`,
}
