FROM python:3.12-slim

WORKDIR /app

# Install dependencies first (layer-cached unless requirements change)
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# Copy application code
COPY agent.py server.py ./

# Non-root user (security best practice)
RUN useradd --uid 1001 --no-create-home --shell /bin/false agent
USER 1001

EXPOSE 8080

# EdgeCore injects: AGENT_DEPLOYMENT_NAME, POD_NAMESPACE, POD_NAME,
#                   OLLAMA_BASE_URL, OTEL_EXPORTER_OTLP_ENDPOINT
CMD ["python", "server.py"]
