package outline

// Seed builds the demo multi-file outline: two documents with nested
// chapters and internal links, including links that live inside chapters a
// user would typically keep collapsed.
func Seed() *Store {
	guide := &File{ID: "f-guide", Name: "guide.md"}
	api := &File{ID: "f-api", Name: "api.md"}

	intro := &Node{ID: "n-intro", Slug: "intro", Title: "Introduction", Level: 1}
	setup := &Node{ID: "n-setup", Slug: "setup", Title: "Setup", Level: 2}
	install := &Node{ID: "n-install", Slug: "install", Title: "Install", Level: 3}
	usage := &Node{ID: "n-usage", Slug: "usage", Title: "Usage", Level: 1}
	basic := &Node{ID: "n-basic", Slug: "basic", Title: "Basic Usage", Level: 2}
	advanced := &Node{ID: "n-advanced", Slug: "advanced", Title: "Advanced Usage", Level: 2}

	install.Body = "Run the installer, then read [Basic Usage](guide.md#usage/basic)."
	install.Links = []*Link{{
		ID: "l-install-basic", FileID: "f-guide", NodeID: "n-install",
		Text: "Basic Usage", Target: "guide.md#usage/basic",
	}}
	advanced.Body = "See [Install](guide.md#intro/setup/install) first, then the [Endpoints](api.md#ref/endpoints)."
	advanced.Links = []*Link{
		{ID: "l-adv-install", FileID: "f-guide", NodeID: "n-advanced",
			Text: "Install", Target: "guide.md#intro/setup/install"},
		{ID: "l-adv-endpoints", FileID: "f-guide", NodeID: "n-advanced",
			Text: "Endpoints", Target: "api.md#ref/endpoints"},
	}

	setup.Children = []*Node{install}
	intro.Children = []*Node{setup}
	usage.Children = []*Node{basic, advanced}
	guide.Root = []*Node{intro, usage}

	ref := &Node{ID: "n-ref", Slug: "ref", Title: "Reference", Level: 1}
	endpoints := &Node{ID: "n-endpoints", Slug: "endpoints", Title: "Endpoints", Level: 2}
	auth := &Node{ID: "n-auth", Slug: "auth", Title: "Authentication", Level: 2}
	endpoints.Body = "Requires [Authentication](api.md#ref/auth). Compare with [Advanced Usage](guide.md#usage/advanced)."
	endpoints.Links = []*Link{
		{ID: "l-ep-auth", FileID: "f-api", NodeID: "n-endpoints",
			Text: "Authentication", Target: "api.md#ref/auth"},
		{ID: "l-ep-advanced", FileID: "f-api", NodeID: "n-endpoints",
			Text: "Advanced Usage", Target: "guide.md#usage/advanced"},
	}
	auth.Body = "Back to [Introduction](guide.md#intro)."
	auth.Links = []*Link{{
		ID: "l-auth-intro", FileID: "f-api", NodeID: "n-auth",
		Text: "Introduction", Target: "guide.md#intro",
	}}
	ref.Children = []*Node{endpoints, auth}
	api.Root = []*Node{ref}

	return NewStore([]*File{guide, api})
}
