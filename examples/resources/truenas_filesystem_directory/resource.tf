# A plain folder inside an existing dataset. It inherits the dataset's ACL,
# like a folder made over SMB would.
resource "truenas_filesystem_directory" "example" {
  path = "${truenas_dataset.example.mountpoint}/example"
}

# A folder with its own mode, on a dataset without an NFSv4 ACL.
resource "truenas_filesystem_directory" "scratch" {
  path = "/mnt/tank/scratch/build"
  mode = "0750"
}

# Owner and ACL come from the ACL resources, as for any other path.
resource "truenas_filesystem_acl" "example" {
  path = truenas_filesystem_directory.example.path
  uid  = 1000
  gid  = 1000
  entries = jsonencode([
    { tag = "owner@", type = "ALLOW", perms = { BASIC = "MODIFY" }, flags = { BASIC = "INHERIT" } },
    { tag = "group@", type = "ALLOW", perms = { BASIC = "READ" }, flags = { BASIC = "INHERIT" } },
  ])
}
