---
description: "LCOM4 measures class cohesion: whether the methods of a class belong together, and how to split a class that does too much."
---

# Class Cohesion (LCOM4)

**Which methods belong together?** LCOM4 counts connected groups of
methods. The analyzer skips recognized constructors, destructors and empty
stubs. A constructor that initializes every field would otherwise connect
unrelated methods.

## Count it yourself, once

Draw an (imaginary) line between two methods when they touch the same field or
call each other. LCOM4 is the number of islands left when you're done:

```php
class UserService
{
    private Database $db;
    private Mailer $mailer;

    // Island 1: these two methods share $db...
    public function find(int $id): User
    {
        return $this->db->find($id);
    }

    public function save(User $user): void
    {
        $this->db->save($user);
    }

    // Island 2: ...and these two share $mailer. No bridge between islands.
    public function sendWelcome(string $email): void
    {
        $this->mailer->send($email, 'welcome');
    }

    public function sendGoodbye(string $email): void
    {
        $this->mailer->send($email, 'goodbye');
    }
}
```

`find` and `save` connect through `$db`. `sendWelcome` and `sendGoodbye`
connect through `$mailer`. Nothing connects the two groups: **LCOM4 = 2**.
This "service" is a repository and a notifier that happen to share a
constructor.

## How to read it

| LCOM4 | Meaning |
|-------|---------|
| **0** | No eligible methods to measure. |
| **1** | All methods connect, directly or through other methods. |
| **2+** | Several groups. Check whether each has its own responsibility. |

In this example, a `UserRepository` could handle storage and a
`WelcomeNotifier` could handle email. Check callers and tests before
splitting the class. A collection of independent static helpers can also
score highly by design.

## See it on your code

```bash
ast-metrics analyze .
```

The `Coupling` block of the summary reports the average LCOM4.
The HTML report lists the score per class on the Classes page. To cap it, the
`architecture` ruleset ships a `max_responsibilities` rule for your
[`.ast-metrics.yaml`](../ci/linting-architecture.md):

```bash
ast-metrics ruleset add architecture
```
