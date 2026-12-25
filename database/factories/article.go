package factories

import (
	"go.laravel.com/factory"

	"app/modules/articles"
)

var Article = factory.New(func(fake *factory.Faker) articles.Article {
	return articles.Article{
		Title:     fake.Sentence(),
		Body:      new(fake.Paragraph()),
		Published: fake.Boolean(50),
	}
}).For(User)
