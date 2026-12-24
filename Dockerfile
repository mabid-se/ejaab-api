# The recipe for packaging the API into a container.

# Stage 1: build the program using the full Go toolbox.
FROM golang:1.27-alpine AS build
WORKDIR /app
COPY . .
RUN CGO_ENABLED=0 go build -o /ejaab-api .

# Stage 2: copy only the finished program into a small, clean image.
FROM alpine:3
COPY --from=build /ejaab-api /ejaab-api
# Run as a normal user, not as root (the all-powerful user).
USER nobody
CMD ["/ejaab-api"]
