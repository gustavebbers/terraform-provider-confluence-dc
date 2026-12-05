variable "sync_webhook_secret" {
  type      = string
  sensitive = true
}

# Notifies a knowledge-sync service whenever a page is created, published
# or removed. Deliveries are signed with the secret (HMAC).
resource "confluencedc_webhook" "knowledge_sync" {
  name   = "knowledge sync"
  url    = "https://sync.example.com/webhooks/confluence"
  events = ["page_created", "page_updated", "page_removed"]
  secret = var.sync_webhook_secret
}
