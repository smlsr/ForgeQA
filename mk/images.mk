# Skill and worker images (ticket K-013). Spec: docs/technical/skills/skill-images.md.
# Every image reference (name:tag) comes from versions.yaml through scripts/versions-env.sh;
# nothing here hard-codes a tag. These targets need Docker with buildx and are not part of `make check`.

IMAGES_ALL := skill-go skill-node skill-ui skill-python skill-java skill-k6 skill-zap skill-sast skill-voice qa-worker
IMAGES ?= $(IMAGES_ALL)
IMAGES_BASE ?= origin/main
IMAGES_BUILD_ARGS ?=
# Bitbucket's Docker service has no buildx plugin: it sets IMAGES_BUILD_CMD='docker build' with DOCKER_BUILDKIT=1.
IMAGES_BUILD_CMD ?= docker buildx build --load
IMAGES_VCS_REF := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
TRIVY ?= trivy
# The gate fails on a Critical CVE with a fix in the OS packages of any layer. Findings in the
# tools themselves (npm, pip, Go binaries) are printed by the report pass and do not fail it.
TRIVY_ARGS ?= --scanners vuln --severity CRITICAL --ignore-unfixed --pkg-types os --exit-code 1
TRIVY_REPORT_ARGS ?= --severity CRITICAL --ignore-unfixed --pkg-types library --exit-code 0
SCAN_REFS ?=

# image_ref NAME prints name:tag for an images[] entry of versions.yaml and fails when it is missing.
define image_ref
ref="$$(scripts/versions-env.sh | sed -n "s/^$$(printf '%s' "$$n" | tr 'a-z-' 'A-Z_')_IMAGE=//p")"; \
if [ -z "$$ref" ]; then echo "images: $$n is not listed in versions.yaml" >&2; exit 1; fi
endef

.PHONY: images images-push images-smoke images-scan images-changed images-pinned

images: ## Build every skill image and qa-worker with buildx (IMAGES="skill-go skill-k6" picks some)
	@set -eu; for n in $(IMAGES); do \
		$(image_ref); \
		ctx="images/$$n"; if [ "$$n" = qa-worker ]; then ctx=.; fi; \
		echo "images: building $$ref"; \
		$(IMAGES_BUILD_CMD) $(IMAGES_BUILD_ARGS) \
			--build-arg "IMAGE_VERSION=$${ref##*:}" --build-arg "VCS_REF=$(IMAGES_VCS_REF)" \
			-f "images/$$n/Dockerfile" -t "$$ref" "$$ctx"; \
	done

images-push: ## Push the images to the registry named in versions.yaml, then pin their digests there
	@set -eu; for n in $(IMAGES); do \
		$(image_ref); \
		echo "images: pushing $$ref"; \
		docker push "$$ref"; \
	done
	scripts/pin-digests.sh

images-pinned: ## Fail when an images[] entry of versions.yaml has no sha256 digest (run after images-push)
	scripts/pin-digests.sh --check

images-smoke: ## Run every tool of every built image from versions.yaml and check uid 10001 (go test ./images -run AC1)
	QA_IMAGES_DOCKER=1 QA_IMAGES="$(IMAGES)" go test ./images/ -run 'AC1' -count=1 -v -timeout 30m

images-scan: ## trivy image over the built images (SCAN_REFS="alpine:3.7" scans those instead); fails on a Critical CVE
	@command -v '$(TRIVY)' >/dev/null || { echo "images-scan: $(TRIVY) not found; see docs/technical/skills/skill-images.md" >&2; exit 1; }
	@set -eu; refs='$(SCAN_REFS)'; \
	if [ -z "$$refs" ]; then for n in $(IMAGES); do $(image_ref); refs="$$refs $$ref"; done; fi; \
	rc=0; for ref in $$refs; do \
		echo "images-scan: $$ref"; \
		log=$$(mktemp); \
		if ! '$(TRIVY)' image $(TRIVY_ARGS) "$$ref" >"$$log" 2>&1; then \
			cat "$$log" >&2; \
			if grep -q 'no space left on device' "$$log"; then \
				echo "images-scan: $$ref scan failed because the runner disk filled" >&2; \
			else \
				echo "images-scan: $$ref has a Critical vulnerability; the CVE ids are listed above" >&2; \
			fi; \
			rc=1; \
		else \
			cat "$$log"; \
		fi; \
		rm -f "$$log"; \
		'$(TRIVY)' image $(TRIVY_REPORT_ARGS) "$$ref" || true; \
	done; exit $$rc

images-changed: ## Print the images whose directory changed against IMAGES_BASE (all when versions.yaml or this file changed)
	@if ! changed="$$(git diff --name-only '$(IMAGES_BASE)...HEAD' 2>/dev/null)"; then echo '$(IMAGES_ALL)'; exit 0; fi; \
	if printf '%s\n' "$$changed" | grep -qxE 'versions.yaml|mk/images.mk'; then echo '$(IMAGES_ALL)'; exit 0; fi; \
	out=""; for n in $(IMAGES_ALL); do \
		pattern="^images/$$n/"; if [ "$$n" = qa-worker ]; then pattern='^(images/qa-worker/|cmd/qa-worker/|go\.(mod|sum)$$)'; fi; \
		if printf '%s\n' "$$changed" | grep -qE "$$pattern"; then out="$$out $$n"; fi; \
	done; echo $$out
