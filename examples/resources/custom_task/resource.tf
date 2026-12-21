# Manage example task.
resource "custom_task" "example" {
  title       = "Example"
  description = "Example"
  complete    = false
  group_id    = "42015d3b-3ab6-4355-8361-b65aa5223a6a"
}