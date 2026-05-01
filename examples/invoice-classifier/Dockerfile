FROM python:3.12-slim

WORKDIR /app

# Install dependencies first (layer caching)
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# Copy source
COPY agent.py server.py ./

# EdgeCore contract: listen on port 8080
EXPOSE 8080

# Health check that EdgeCore's operator uses
HEALTHCHECK --interval=10s --timeout=3s --start-period=15s --retries=3 \
  CMD python3 -c "import urllib.request; urllib.request.urlopen('http://localhost:8080/health')"

# Run as non-root
RUN adduser --disabled-password --gecos '' appuser
USER appuser

CMD ["python3", "server.py"]
