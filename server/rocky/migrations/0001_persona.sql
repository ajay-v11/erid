CREATE TABLE rocky_persona (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    tone TEXT NOT NULL CHECK (tone IN ('warm','calm','straight')),
    prompt TEXT NOT NULL
) STRICT;
