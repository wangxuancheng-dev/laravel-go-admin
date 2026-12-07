package factories

import (
	"time"

	"go.laravel.com/factory"

	"app/modules/announcements"
)

// Announcement is a published workspace announcement.
var Announcement = factory.New(func(fake *factory.Faker) announcements.Announcement {
	return announcements.Announcement{
		Title:       fake.Sentence(),
		Body:        fake.Paragraph(),
		PublishedAt: new(time.Now()),
	}
})
