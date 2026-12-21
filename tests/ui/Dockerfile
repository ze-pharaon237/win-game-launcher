# Tests de la page (make test-ui) : l'image Playwright de Microsoft fournit les navigateurs, il
# n'y manque que le paquet Python. Construite une fois par make test-ui, puis gardée par Docker.
FROM mcr.microsoft.com/playwright/python:v1.49.0-noble
RUN pip install --no-cache-dir --break-system-packages playwright==1.49.0
