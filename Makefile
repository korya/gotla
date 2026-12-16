.PHONY: release
release: export VERSION := $(VERSION)
release:
	@python3 scripts/release.py prepare "$$VERSION"
