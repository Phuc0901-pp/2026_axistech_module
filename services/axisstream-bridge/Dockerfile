FROM python:3.12-slim

WORKDIR /app
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PYTHONPATH=/app/src

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY src ./src

RUN groupadd -g 10002 bridgeuser && useradd -u 10002 -g bridgeuser -s /sbin/nologin -M bridgeuser && chown -R bridgeuser:bridgeuser /app
USER bridgeuser

EXPOSE 8001
CMD ["uvicorn", "axisstream_bridge.interfaces.api.app:app", "--host", "0.0.0.0", "--port", "8001"]
