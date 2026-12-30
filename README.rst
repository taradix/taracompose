TaraCompose
===========

.. image:: https://github.com/taradix/taracompose/actions/workflows/test.yml/badge.svg
   :target: https://github.com/taradix/taracompose/actions/workflows/test.yml
   :alt: Test

Runs docker compose with the taradix deploy policy: it recreates the services
whose config files changed, and runs the images CI built for the checked-out
commit.

``docker compose up`` recreates a container when its image or service
definition changes, but not when a file it mounts does. So a change to only
``prometheus.yml`` or an nginx config never loads. TaraCompose fingerprints the
files each service mounts and labels the service with that fingerprint. A
changed file changes the label, so ``docker compose up`` recreates exactly that
service.

Usage
-----

Run it in the project directory. It reads ``COMPOSE_FILE`` and ``.env`` the
way docker compose does. Like ssh with a private key, it refuses a ``.env``
that others than its owner can read or write: run ``chmod 600 .env``.

.. code-block:: text

    > taracompose plan
    prometheus: files changed

    > taracompose up --detach --remove-orphans --wait --no-build

    > taracompose run --rm api alembic downgrade -1

    > taracompose down

``plan`` lists the services ``up`` would recreate because of their files.
Services whose image or definition changed are recreated too, by docker
compose itself, but ``plan`` doesn't list those.

``up`` pulls the images, runs ``docker compose up`` with the given flags and
the fingerprints, removes the project's old images, and lists the project's
services. It stops at the first step that fails, except removing images: a
failure there is reported without failing ``up``.

An old image is one in a repository the project's services use, such as
``nginx``, that no service names and that was created more than a week ago.
Docker refuses to remove an image a container uses, so another project's
running containers keep theirs.

Any other command, like ``down``, ``run``, ``ps`` or ``logs``, runs as
``docker compose`` with the same arguments and the fingerprints, so a container
it creates is labelled as ``up`` would label it. ``version`` prints
TaraCompose's version; ``docker compose version`` prints docker compose's.

Every command sets ``IMAGE_TAG`` to the checked-out commit, the tag CI gives
the images it builds, unless the environment sets it. Set ``IMAGE_TAG=dev`` to
use images built locally.

What counts as a config file
----------------------------

The git-tracked files a service mounts from the project directory, as bind
mounts (files or directories) or as ``configs``. That includes files in
submodules, like ``taracert``'s scripts.

- **Untracked files are skipped**, so data a service writes into a mounted
  directory doesn't recreate it on every deploy.
- **Mounts outside the project are skipped**, like ``/var/run/docker.sock`` or
  ``/proc``.
- **Named volumes are skipped**: they hold data, not config.

The fingerprint is a SHA-256 of each file's path and contents, in the
``com.taradix.taracompose.config-hash`` label.

The first ``up`` with TaraCompose adds the label to every service that mounts
files, so it recreates them all once.

In a project
------------

Download a pinned release in the project's ``Makefile``, and deploy with it.
Set ``TARACOMPOSE_VERSION`` to the latest of the `releases
<https://github.com/taradix/taracompose/releases>`_; Renovate keeps it current
from there. ``.bin/taracompose`` links to the pinned binary, so you can run it
by hand on a host.

.. code-block:: make

    # renovate: datasource=github-releases depName=taradix/taracompose
    TARACOMPOSE_VERSION := vX.Y.Z
    TARACOMPOSE := .bin/taracompose-$(TARACOMPOSE_VERSION)

    $(TARACOMPOSE):
    	@mkdir -p .bin
    	@rm -f .bin/taracompose*
    	@curl -sSfL https://github.com/taradix/taracompose/releases/download/$(TARACOMPOSE_VERSION)/taracompose_linux_$$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz | tar -xz -C .bin taracompose
    	@mv .bin/taracompose $@
    	@ln -s $(notdir $@) .bin/taracompose

    deploy: $(TARACOMPOSE)
    	@$(TARACOMPOSE) up --detach --remove-orphans --wait --no-build

    undeploy: $(TARACOMPOSE)
    	@$(TARACOMPOSE) down

Add ``.bin/`` to ``.gitignore``. For Renovate to bump ``TARACOMPOSE_VERSION``,
add a custom manager to ``.github/renovate.json``. The taradix repositories
get it from the ``github>taradix/.github`` preset:

.. code-block:: json

    {
      "customType": "regex",
      "description": "Update TARACOMPOSE_VERSION in the Makefile",
      "managerFilePatterns": ["/(^|/)Makefile$/"],
      "matchStrings": [
        "# renovate: datasource=(?<datasource>\\S+) depName=(?<depName>\\S+)\\s+\\S+_VERSION := (?<currentValue>\\S+)"
      ]
    }

Development
-----------

.. code-block:: text

    > go test ./...
    > go vet ./...
    > gofmt -l .

The tests need ``git``.

Every push to ``main`` that passes the tests is a release: CI tags it
``v0.0.<run number>`` and GoReleaser publishes the ``linux/amd64`` and
``linux/arm64`` binaries, with release notes from the commits. Projects pin a
version, and Renovate bumps it.
