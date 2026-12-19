# Image de compilation de l'installeur : makensis (NSIS 3) sous Linux. Elle part de l'image
# Go déjà utilisée par le Makefile, pour ne rien télécharger de plus que le paquet nsis.
# Construite par make setup (cible nsis-image), une fois puis en cache.
FROM golang:1.26-bookworm
RUN apt-get update \
 && apt-get install -y --no-install-recommends nsis \
 && rm -rf /var/lib/apt/lists/*
