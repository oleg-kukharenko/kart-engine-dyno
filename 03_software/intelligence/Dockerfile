# SPDX-License-Identifier: Apache-2.0
FROM python:3.12-slim

WORKDIR /app
COPY pyproject.toml ./
COPY src ./src
RUN python -m pip install --no-cache-dir --upgrade pip \
    && python -m pip install --no-cache-dir .

CMD ["python", "-c", "import intelligence; print(intelligence.__doc__)"]
