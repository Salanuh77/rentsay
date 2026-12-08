FROM python:3.12-slim
WORKDIR /loader
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY import_boundaries.py .
USER 65532:65532
ENTRYPOINT ["python", "/loader/import_boundaries.py"]
