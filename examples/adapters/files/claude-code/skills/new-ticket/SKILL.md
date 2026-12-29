---
name: new-ticket
description: Create a ticket as a Markdown file in tickets/. Use it when somebody asks for a new ticket.
---

# A new ticket

1. Take the highest number of a file in `tickets/` plus one.
2. Create `tickets/<number>.md`:

   ```markdown
   # <title>

   state: open

   <what has to be done, and how somebody can tell that it is done>
   ```

3. Say which number the ticket has. Do not start to work on it.
