package org.bukkit.craftbukkit.help;

import java.util.Collections;
import java.util.Map;
import java.util.TreeMap;
import org.bukkit.help.HelpMap;
import org.bukkit.help.HelpTopic;
import org.bukkit.help.HelpTopicComparator;

/** Command libraries take topics out of the field of this class when a command goes. */
public abstract class SimpleHelpMap implements HelpMap {
    protected final Map<String, HelpTopic> helpTopics =
            Collections.synchronizedMap(new TreeMap<>(HelpTopicComparator.topicNameComparatorInstance()));
}
