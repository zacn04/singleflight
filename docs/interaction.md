# Intervention design

The intervention should feel like a brief interruption at a terminal. Read it top to bottom, with the original work closest to hand.

Use paper (#fafaf9), ink (#191919), secondary text (#595959), a rule (#d5d5d3), night (#171717) and light text (#f5f5f4). In dark mode reverse the contrast and adjust secondary text. Use the native system sans for speech and controls. Reserve the system monospace for the wordmark, elapsed time and slot counts.

A compact, left-aligned reading column works on the page and at a prompt.

    singleflight
    You already have something in flight.

    Active session       Claude Code
    Duration                  24m 13s
    Available slots               0/1

    While you wait
    ...

    Return to session    Save idea for later
    Check again          Override …

The original work gets the primary action. The override timer sits below the controls so the countdown stays secondary. Keep time readable without animation. Show a text alternative when there is no tab to focus. Open a new tab only on an explicit request to reopen the original chat. A dismissible notice leaves the page usable during a coordinator outage.
