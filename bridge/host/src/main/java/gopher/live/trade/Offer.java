package gopher.live.trade;

import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.List;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MerchantRecipe;

/** One offer of a merchant, in the form in which villagers are saved. */
public final class Offer extends MerchantRecipe {
    private static final String FIXED = "Paper.IgnoreDiscounts";

    private final int merchant;
    private final int index;

    private Offer(ItemStack result, Compound form, int merchant, int index) {
        super(result, form.integer("uses", 0), form.integer("maxUses", 4), form.flag("rewardExp", true), form.integer("xp", 1),
                (float) form.decimal("priceMultiplier", 0), form.integer("demand", 0), form.integer("specialPrice", 0),
                form.flag(FIXED, false));
        for (String side : List.of("buy", "buyB")) {
            if (form.compound(side) != null) {
                super.addIngredient(Stacks.fromForeign(form.compound(side)));
            }
        }
        this.merchant = merchant;
        this.index = index;
    }

    static Offer read(Compound form, int merchant, int index) {
        return new Offer(Stacks.fromForeign(form.compound("sell")), form, merchant, index);
    }

    static Compound write(MerchantRecipe offer) {
        List<ItemStack> price = offer.getIngredients();
        if (price.isEmpty() || price.getFirst().isEmpty()) {
            throw new IllegalArgumentException("an offer needs something that has to be paid");
        }
        Compound.Builder form = Compound.builder().put("buy", Stacks.toTemplate(price.getFirst()));
        if (price.size() > 1 && price.get(1) != null && !price.get(1).isEmpty()) {
            form.put("buyB", Stacks.toTemplate(price.get(1)));
        }
        return form.put("sell", Stacks.toTemplate(offer.getResult())).put("uses", offer.getUses())
                .put("maxUses", offer.getMaxUses()).put("rewardExp", Nbt.flag(offer.hasExperienceReward()))
                .put("xp", offer.getVillagerExperience()).put("priceMultiplier", offer.getPriceMultiplier())
                .put("demand", offer.getDemand()).put("specialPrice", offer.getSpecialPrice())
                .put(FIXED, Nbt.flag(offer.shouldIgnoreDiscounts())).build();
    }

    private void changed() {
        Merchants.replace(merchant, index, this);
    }

    @Override
    public void addIngredient(ItemStack item) {
        super.addIngredient(item);
        changed();
    }

    /** Without a price there is no offer, so it waits for the next one. */
    @Override
    public void removeIngredient(int at) {
        super.removeIngredient(at);
        if (!getIngredients().isEmpty()) {
            changed();
        }
    }

    @Override
    public void setIngredients(List<ItemStack> price) {
        super.setIngredients(price);
        if (!price.isEmpty()) {
            changed();
        }
    }

    @Override
    public void setUses(int uses) {
        super.setUses(uses);
        changed();
    }

    @Override
    public void setMaxUses(int uses) {
        super.setMaxUses(uses);
        changed();
    }

    @Override
    public void setDemand(int demand) {
        super.setDemand(demand);
        changed();
    }

    @Override
    public void setSpecialPrice(int price) {
        super.setSpecialPrice(price);
        changed();
    }

    @Override
    public void setExperienceReward(boolean reward) {
        super.setExperienceReward(reward);
        changed();
    }

    @Override
    public void setVillagerExperience(int points) {
        super.setVillagerExperience(points);
        changed();
    }

    @Override
    public void setPriceMultiplier(float factor) {
        super.setPriceMultiplier(factor);
        changed();
    }

    @Override
    public void setIgnoreDiscounts(boolean ignore) {
        super.setIgnoreDiscounts(ignore);
        changed();
    }
}
