package factories

import (
	"go.laravel.com/factory"

	"app/modules/articles"
)

var Article = factory.New(func(fake *factory.Faker) articles.Article {
	return articles.Article{
		Title:     fake.Sentence(),
		Slug:      fake.Unique().Slug(),
		Body:      new(fake.Paragraph()),
		Published: fake.Boolean(50),
	}
}).For("user", User)
