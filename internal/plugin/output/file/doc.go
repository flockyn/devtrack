// Package file is the output that copies the report into a local folder,
// such as one a sync client keeps in step with other machines.
//
// An [[outputs]] section with type file gives the folder's path, absolute or
// starting with ~. Publish writes the report file under its own name into the
// folder, creating the folder when needed and replacing an older copy
// atomically. A run without a report writes nothing.
package file
