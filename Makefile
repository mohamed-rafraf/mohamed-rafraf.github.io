.PHONY: serve build icons card

serve: ## preview on http://localhost:8080, reloads on save
	go run . serve

build: ## write the site to ./dist
	go run . build

icons: ## download icons named in site.yaml but missing from ./icons
	go run . icons

card: ## write dist/card.html, the link preview image as a page
	go run . card
