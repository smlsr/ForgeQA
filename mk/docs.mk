# Living documentation: two MkDocs Material sites (docs/technical, docs/user)
# and the page checks. Built in the squidfunk/mkdocs-material image, so the
# host needs Docker and nothing else. Spec: FORGEQA/spec/DOCS.md.

DOCKER ?= docker
DOCS_UID := $(shell id -u)
DOCS_GID := $(shell id -g)

# `scripts/versions-env.sh --get <name>` wins once versions.yaml lists the entry.
MKDOCS_MATERIAL_VERSION ?= $(shell scripts/versions-env.sh --get mkdocs-material 2>/dev/null || echo 9.5.44)
LYCHEE_VERSION ?= $(shell scripts/versions-env.sh --get lychee 2>/dev/null || echo 0.24.2)
MKDOCS_IMAGE ?= squidfunk/mkdocs-material:$(MKDOCS_MATERIAL_VERSION)
LYCHEE_IMAGE ?= lycheeverse/lychee:$(LYCHEE_VERSION)

DOCS_SITES := technical user
DOCS_OUT := bin/docs
DOCS_RUN = $(DOCKER) run --rm --user $(DOCS_UID):$(DOCS_GID) -v "$(CURDIR)":/work -w /work

DOCS_BUILD = for site in $(DOCS_SITES); do \
	echo "docs: building $$site"; \
	$(DOCS_RUN) $(MKDOCS_IMAGE) build --strict -f docs/mkdocs.$$site.yml || exit 1; \
done

DOCS_LINKS = for site in $(DOCS_SITES); do \
	echo "docs: checking links in $$site"; \
	$(DOCS_RUN) $(LYCHEE_IMAGE) --offline --no-progress --include-fragments \
		--root-dir /work/$(DOCS_OUT)/$$site "$(DOCS_OUT)/$$site/**/*.html" || exit 1; \
done

CHECK_TARGETS += docs-check

.PHONY: docs docs-serve docs-check

docs: ## Build the technical and user sites (strict) into bin/docs/{technical,user}
	@$(DOCS_BUILD)

docs-serve: ## Serve the technical site on :8000 and the user site on :8001 with live reload
	@trap 'kill 0' EXIT INT TERM; \
	$(DOCS_RUN) -p 8001:8001 $(MKDOCS_IMAGE) serve -f docs/mkdocs.user.yml -a 0.0.0.0:8001 & \
	$(DOCS_RUN) -p 8000:8000 $(MKDOCS_IMAGE) serve -f docs/mkdocs.technical.yml -a 0.0.0.0:8000

docs-check: ## Check page frontmatter, ownership, images and Mermaid, build both sites, check built links offline
	go run ./cmd/docs-check
	@$(DOCS_BUILD)
	@$(DOCS_LINKS)
